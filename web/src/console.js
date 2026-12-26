/**
 * <rag-console>: the commands, each in its cells, and the prompt.
 *
 * The shell session's state is in a Session (session.js), which renders
 * nothing; this element draws its commands. What's only the view's is in
 * controllers: the Scroller (scroller.js), the Selection (selection.js)
 * and the find bar (find-bar.js). Feedback with nowhere else to show, like
 * "Copied", goes out as a "note" event; and what's its window's to do, as
 * "palette", "newwindow" and "openfile" events (client.js, page.js, app-window.js).
 *
 * A window may have several, of which one is in front: the others, in an
 * element of the class "behind", leave the page's keys alone.
 */
import {LitElement, html, nothing} from "lit";
import {createPrompt, highlighted, clearLine} from "./editor.js";
import {OutputView} from "./output.js";
import {dispatch, matches, MAC} from "./keys.js";
import {encodeKey} from "./termkeys.js";
import {bindings, KEYMAP, keysFor} from "./keymap.js";
import {baseName, paging} from "./session.js";
import {Scroller} from "./scroller.js";
import {Selection} from "./selection.js";
import {Finder} from "./find-bar.js";
import {inputIcon, pausedIcon, stateIcon} from "./icons.js";

/** @typedef {import("./session.js").Command<OutputView>} Command */

/**
 * Whether the key comes with text selected: in a text field, or on the page.
 * @param {KeyboardEvent} e
 */
function textSelected(e) {
    const t = e.target;
    return t instanceof HTMLInputElement ? t.selectionStart !== t.selectionEnd : !getSelection()?.isCollapsed;
}

/** When a command ran, briefly and in full. (Shared, as a DateTimeFormat takes a while to make.) */
const TIME = new Intl.DateTimeFormat([], {hour: "numeric", minute: "2-digit"});
const DATE_TIME = new Intl.DateTimeFormat([], {dateStyle: "short", timeStyle: "medium"});

/** The keys left to the browser (see browserKey). */
const BROWSER_KEYS = KEYMAP.browser.flatMap((e) => keysFor(e, MAC));

/**
 * Whether text is edited at target: the prompt, the find box, a program's
 * input.
 * @param {EventTarget | null} target
 */
function editable(target) {
    return target instanceof HTMLElement && (target.isContentEditable || target.matches("input, textarea"));
}

/**
 * Whether e is one of the platform's text editing keys: select all, cut,
 * paste, undo, redo, and moving or deleting by word or line.
 * @param {KeyboardEvent} e
 */
function editingKey(e) {
    // Alt-Home and the like are the browser's (Alt-Backspace is ours).
    if (e.altKey) return false;
    return /^(Arrow\w+|Home|End|Backspace|Delete|Insert)$/.test(e.key) || ["a", "x", "v", "z", "y"].includes(e.key.toLowerCase());
}

/** Whether the focus is where a console that starts shouldn't take it from: a palette, an address being typed. */
function elsewhere() {
    return document.activeElement !== document.body && !document.activeElement?.closest("rag-console");
}

/** @param {number} ms */
function formatDuration(ms) {
    if (ms < 10_000) return `${(ms / 1000).toFixed(1)}s`;
    const s = Math.round(ms / 1000);
    if (s < 60) return `${s}s`;
    const m = Math.floor(s / 60);
    if (m < 60) return `${m}m ${s % 60}s`;
    return `${Math.floor(m / 60)}h ${m % 60}m`;
}

const copyIcon = html`<svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="1" fill="none" stroke="currentColor"/><path d="M10.5 3.5v-1a1 1 0 0 0-1-1h-6a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h1" fill="none" stroke="currentColor"/></svg>`;
const referIcon = html`<svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true"><path d="M9 4.5l1.2-1.2a2.5 2.5 0 0 1 3.5 3.5L11 9.5a2.5 2.5 0 0 1-3.5 0M7 11.5l-1.2 1.2a2.5 2.5 0 0 1-3.5-3.5L5 6.5a2.5 2.5 0 0 1 3.5 0" fill="none" stroke="currentColor"/></svg>`;
const askIcon = html`<svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true"><path d="M3 2.5h10a1 1 0 0 1 1 1v7a1 1 0 0 1-1 1H8l-3 3v-3H3a1 1 0 0 1-1-1v-7a1 1 0 0 1 1-1z" fill="none" stroke="currentColor" stroke-linejoin="round"/></svg>`;
const stopIcon = html`<svg viewBox="0 0 16 16" width="11" height="11" aria-hidden="true"><rect x="3" y="3" width="10" height="10" rx="1" fill="currentColor"/></svg>`;

export class ConsoleElement extends LitElement {
    /** @param {import("./session.js").Session<OutputView>} session */
    constructor(session) {
        super();
        this.session = session;
        /** Where the shell is starting, if it's another machine. */
        this.connectingTo = "";
        this.scroller = new Scroller(this);
        this.selection = new Selection(this);
        this.finder = new Finder(this);
        /**
         * Keys to leave to what the console is in, such as an editor with
         * keys of its own.
         * @type {(e: KeyboardEvent) => boolean}
         */
        this.leaves = () => false;
        /**
         * Goes back (or forward) a directory, from an empty line: by the
         * shell, unless what the console is in has a history of its own.
         * @type {(back: boolean) => void}
         */
        this.move = (back) => session.move(back);
        /**
         * What of the shell's state the prompt shows, by name ("git",
         * "venv"; see session/status.go): what the console is in doesn't.
         * @type {string[]}
         */
        this.promptShows = [];
        /** Whether commands have a button to copy a reference to them, for a coding agent there to read. */
        this.refers = false;
        /**
         * Asks about a command, if what the console is in has something to ask.
         * @type {((c: Command) => void) | undefined}
         */
        this.askAbout = undefined;
        /** Whether the console has been drawn: see starting. */
        this.drawn = false;
        /** Interval that re-renders while a command runs, for its duration. */
        this.ticker = 0;
        /** The mode at the last update, to tell when it changes. */
        this.lastMode = session.mode;
        /** Whether the password field was there at the last update. */
        this.hadSecret = false;
        /** @type {OutputView | null} the output showing its program's cursor */
        this.cursorIn = null;
        /** @type {import("./screen.js").Screen | null} the running program's full screen */
        this.screen = null;
        /** @type {Command | null} the running program, if the size is its full screen's (Scroller.sendSize) */
        this.sizedFor = null;
        /** @type {WeakMap<Command, HTMLElement>} each command's highlighted input, made once */
        this.inputViews = new WeakMap();
        const {view, acceptSuggestion, dispose} = createPrompt({
            onSubmit: (text) => this.submit(text),
            // To the running command, or else ending the shell.
            onEOF: () => session.input("\x04") || session.end(),
            onSuspend: () => session.suspend(),
            // While a command runs, the prompt is its input: its program's
            // history, not the shell's, and completion only from a program
            // that reads the line in readline.
            history: () => (session.running ? session.running.history : session.history),
            complete: (before) => session.complete(before),
            suggest: (line) => session.suggest(line),
            move: (back) => this.move(back),
        });
        this.prompt = view;
        this.acceptSuggestion = acceptSuggestion;
        this.disposePrompt = dispose;
        session.on("change", () => this.requestUpdate());
        session.on("pager", ({command, from}) => this.pagerChanged(command, from));
        session.on("clear", (command) => this.cleared(command));
        session.on("unread", (text) => this.typeAhead(text));
        session.on("searched", ({command, found}) => this.finder.answered(command, found));
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    connectedCallback() {
        super.connectedCallback();
        // Before anything else gets the key, wherever the focus is.
        window.addEventListener("keydown", this.globalKey, true);
        // After everything else has had the key.
        window.addEventListener("keydown", this.browserKey);
        window.addEventListener("focus", this.pageFocused);
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        window.removeEventListener("keydown", this.globalKey, true);
        window.removeEventListener("keydown", this.browserKey);
        window.removeEventListener("focus", this.pageFocused);
    }

    dispose() {
        this.remove();
        clearInterval(this.ticker);
        this.scroller.dispose();
        this.disposePrompt();
        for (const c of this.session.commands) c.output.dispose();
    }

    /** Whether another console is in front of it. */
    get behind() {
        return this.closest(".behind") !== null;
    }

    /**
     * The output of a new command, for the session.
     * @param {number} id 0 for the shell's own
     * @param {string} dir where it ran
     */
    newOutput(id, dir) {
        return new OutputView({
            isShell: id === 0,
            range: (cell, from, to) => this.session.lines(id, cell, from, to),
            dir,
            steady: (change) => this.scroller.steady(change),
            onFold: () => this.requestUpdate(),
            // Whether the session's prompting changed with it.
            onPrompt: () => this.session.emit("change"),
            onRender: () => {
                this.scroller.follow();
                this.finder.outputChanged();
            },
            onLoad: () => this.finder.highlight(),
        });
    }

    /**
     * A command's element, once it's drawn: what its output is in.
     * @param {Command} c
     */
    commandEl(c) {
        return /** @type {HTMLElement | null} */ (c.output.el.closest(".command"));
    }

    /**
     * Focuses where the user types: the password field if there is one, else the prompt.
     * @param {FocusOptions} [options]
     */
    focusInput(options) {
        const field = /** @type {HTMLElement | null} */ (this.querySelector(".secret-input, .raw-input"));
        if (field) field.focus(options);
        else this.prompt.focus();
    }

    /** The page has the focus: it goes to where the user types, unless it was somewhere in it. */
    pageFocused = () => {
        if (!this.behind && document.activeElement === document.body) this.focusInput();
    };

    /**
     * Types text where the user types, as if typed there.
     * @param {string} text
     */
    typeInput(text) {
        if (this.session.raw) {
            this.focusInput();
            this.session.input(text);
            return;
        }
        const secret = /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"));
        if (secret) {
            secret.focus();
            secret.setRangeText(text, secret.selectionStart ?? secret.value.length, secret.selectionEnd ?? secret.value.length, "end");
        } else {
            this.prompt.focus();
            this.prompt.dispatch(this.prompt.state.replaceSelection(text), {userEvent: "input.type", scrollIntoView: true});
        }
    }

    /**
     * Keys that work everywhere: at the prompt, in the password field, on a
     * selected command, in the find bar, or with the focus nowhere.
     * @param {KeyboardEvent} e
     */
    globalKey = (e) => {
        if (e.isComposing || this.behind) return;
        if (isRawInput(e.target) && forProgram(e)) return; // see rawKey
        if (this.leaves(e)) return;
        dispatch(e, bindings("everywhere", {
            // One, however long it's held.
            palette: () => void this.dispatchEvent(new Event("palette")),
            newWindow: (e) => void (e.repeat || this.dispatchEvent(new Event("newwindow"))),
            // As in fish, Ctrl-F at the end of the line accepts the suggestion.
            find: () => (this.prompt.hasFocus && this.acceptSuggestion()) || this.finder.show(),
            findNext: () => this.finder.again(1),
            findPrevious: () => this.finder.again(-1),
            interrupt: (e) => this.interrupt(e),
            copy: (e) => this.copyKey(e),
            stop: () => this.session.stop(),
            previousCommand: () => this.selection.move(-1),
            nextCommand: () => this.selection.move(1),
            backToPrompt: () => this.backToPrompt(),
        }));
    };

    /**
     * The browser's own shortcuts, for a key nothing here took: off, as in a
     * native app, so a stray Ctrl-S, F5 or Alt-Left doesn't save, reload or
     * leave the page. Text editing keeps its keys where text is edited, as
     * does copying anywhere; and the "browser" keys in keymap.js keep theirs.
     * @param {KeyboardEvent} e
     */
    browserKey = (e) => {
        if (this.behind || e.defaultPrevented || e.isComposing || ["Control", "Shift", "Alt", "Meta", "AltGraph"].includes(e.key)) return;
        // App shortcuts: Cmd on a Mac (where Ctrl and Option keys edit or
        // type), Ctrl or Alt elsewhere; and the function keys.
        const command = MAC ? e.metaKey : (e.ctrlKey || e.altKey) && !e.getModifierState("AltGraph");
        if (!command && !/^F\d+$/.test(e.key)) return;
        if (BROWSER_KEYS.some((k) => matches(e, k))) return;
        if (matches(e, "Mod-c") || matches(e, "Ctrl-Insert")) return;
        if (editable(e.target) && editingKey(e)) return;
        e.preventDefault();
    };

    /**
     * Ctrl-L, in stages, each going further than the last: to the prompt,
     * the view left where it is; then to the end, the prompt in its usual
     * place; then, like clear in a terminal, the prompt to the top.
     */
    backToPrompt() {
        const field = this.querySelector(".secret-input, .raw-input");
        const focused = field ? field === document.activeElement : this.prompt.hasFocus;
        if (this.selection.selected) this.selection.unselect(false);
        else if (!focused) this.focusInput();
        else if (!this.scroller.following && !this.scroller.atEnd()) this.scroller.toPrompt();
        else this.scroller.clear();
    }

    /**
     * Ctrl-C. Off a Mac, with text selected, it copies, as usual there.
     * Otherwise it interrupts the running command, or closes a finished
     * one's pager, or copies the selected command and its output, or, as in
     * a shell, clears the prompt.
     * @param {KeyboardEvent} e
     */
    interrupt(e) {
        if (!MAC && textSelected(e)) return false;
        if (this.session.interrupt()) return true;
        const c = this.selection.selected;
        const paged = c && paging(c) ? c : this.session.commands.find(paging);
        if (paged) {
            this.session.send({type: "pager", id: paged.id, action: "close"});
            return true;
        }
        if (c) this.copy(c);
        else clearLine(this.prompt);
        return true;
    }

    /**
     * Cmd-C, or Ctrl-Shift-C: copies the selected text, or else the selected
     * command and its output. Never interrupts.
     * @param {KeyboardEvent} e
     */
    copyKey(e) {
        if (textSelected(e)) {
            if (MAC) return false; // the browser's own Cmd-C
            document.execCommand("copy");
            return true;
        }
        const c = this.selection.selected;
        if (!c) return false;
        this.copy(c);
        return true;
    }

    /**
     * Copies a command and all its output, as a transcript.
     * @param {Command} c
     */
    async copy(c) {
        const {text, why} = await c.output.allText();
        navigator.clipboard.writeText(`$ ${c.input}\n${text}`.trimEnd() + "\n").then(
            () => this.note(why ? `Copied the end of the output. ${why}` : "Copied the command and its output"),
            () => this.note("Couldn't copy"));
    }

    /**
     * Copies what an agent on the shell's machine can read a command by, or all of them.
     * @param {Command} [c]
     */
    copyReference(c) {
        navigator.clipboard.writeText(this.session.reference(c)).then(
            () => this.note("Copied. Paste it to an agent on this host"),
            () => this.note("Couldn't copy"));
    }

    /**
     * Says something briefly: feedback for an action with nothing else to
     * show for it.
     * @param {string} text
     */
    note(text) {
        this.dispatchEvent(new CustomEvent("note", {detail: text, bubbles: true}));
    }

    /**
     * Enter in the prompt: run a command, or send a line to the running one.
     * @param {string} text
     */
    submit(text) {
        if (this.session.line(text)) return;
        if (!this.session.run(text)) return;
        this.selection.selected = null;
        this.scroller.toEnd();
    }

    /**
     * A key in the raw input: a key that isn't text, as the terminal sends
     * it. Text comes as input events (rawInput).
     * @param {KeyboardEvent} e
     */
    rawKey = (e) => {
        if (e.isComposing || !forProgram(e) || this.leaves(e)) return;
        const data = encodeKey(e, {appCursor: this.session.running?.keys.appCursor, mac: MAC});
        if (data === null) return;
        e.preventDefault();
        this.session.input(data);
    };

    /**
     * Text typed, composed or pasted in the raw input, sent as it is but for
     * newlines, which a terminal sends as Enter does.
     * @param {Event} e
     */
    rawInput = (e) => {
        if (/** @type {InputEvent} */ (e).isComposing) return;
        const field = /** @type {HTMLTextAreaElement} */ (e.target);
        const text = field.value;
        field.value = "";
        if (!text) return;
        const sent = text.replace(/\r?\n/g, "\r");
        // A program that brackets pastes takes them as text, not as keys
        // to act on, Enter among them; nothing in one may end it early.
        if (/** @type {InputEvent} */ (e).inputType === "insertFromPaste" && this.session.running?.keys.bracketedPaste) {
            this.session.input(`\x1b[200~${sent.replaceAll("\x1b[201~", "")}\x1b[201~`);
        } else {
            this.session.input(sent);
        }
    };

    /**
     * What was typed ahead to a command that didn't read it: in the prompt,
     * to run, as a terminal's shell would read it next.
     * @param {string} text
     */
    typeAhead(text) {
        const {doc} = this.prompt.state;
        this.prompt.dispatch({changes: {from: 0, insert: doc.length ? text : text.trimEnd()}});
        if (!doc.length) this.prompt.dispatch({selection: {anchor: this.prompt.state.doc.length}});
    }

    /**
     * Puts a command in the prompt, to run or not, in place of what's there,
     * which undoing brings back.
     * @param {string} command
     */
    offer(command) {
        const insert = command.trimEnd();
        this.prompt.dispatch({changes: {from: 0, to: this.prompt.state.doc.length, insert}, selection: {anchor: insert.length}, userEvent: "input"});
        this.focusInput();
    }

    /**
     * A command cleared the terminal (clear, or a tool that starts over): the
     * view starts at the command, or once it's done with nothing to show, at
     * the prompt. What was above is still there, scrolled up to.
     * @param {Command} c
     */
    async cleared(c) {
        await this.updateComplete;
        if (this.scroller.following && (!c.done || c.output.empty)) this.scroller.clear();
    }

    /** @param {SubmitEvent} e */
    submitSecret(e) {
        e.preventDefault();
        const input = /** @type {HTMLInputElement} */ (this.querySelector(".secret-input"));
        this.session.input(input.value + "\n");
        input.value = "";
    }

    /**
     * A command's pager changed state.
     * @param {Command} c
     * @param {import("./session.js").PagerState | null} from its state before
     */
    pagerChanged(c, from) {
        const scroller = this.scroller;
        // Keep the command at the top of the view while it pages, unless
        // the user had scrolled away.
        if (scroller.following) scroller.keep(c.pager?.state === "open" ? c : null);
        // The first time it waits to be read, it's what to read: it takes
        // the keyboard, unless the user is typing.
        const read = c.pager?.state === "paused" && from === "open" && !this.selection.selected
            && this.prompt.hasFocus && this.prompt.state.doc.length === 0;
        this.updateComplete.then(() => {
            if (read) this.selection.select(c, "top");
            scroller.follow();
            scroller.readAhead();
        });
    }

    /**
     * A click in a command selects it. One in empty space, or anywhere on
     * the prompt's row (its folder, its gutter), focuses the prompt, unless
     * it ends a text selection. A selection of only white space doesn't
     * count: a click that moves a little can select a line break.
     * @param {MouseEvent} e
     */
    clickCells(e) {
        if (this.clickLink(e)) return;
        this.selection.click(e);
        const target = /** @type {HTMLElement} */ (e.target);
        const empty = target.matches(".cells, .commands, .spacer")
            || Boolean(target.closest(".cell.current")) && !target.closest(".cm-editor, input")
            // A program reading keys is typed to in its output.
            || this.session.raw && target.closest(".command") === this.commandEl(/** @type {Command} */ (this.session.running));
        if (empty && !getSelection()?.toString().trim()) this.focusInput();
    }

    /**
     * A click on a file link from output (OSC 8, or a location such as
     * main.go:12 found in it) opens the file, as an "openfile" event: the
     * browser won't open file:// links.
     * @param {MouseEvent} e
     */
    clickLink(e) {
        const a = /** @type {HTMLElement} */ (e.target).closest("a.link.file");
        if (!(a instanceof HTMLAnchorElement)) return false;
        e.preventDefault();
        e.stopPropagation();
        if (e.button <= 1) this.dispatchEvent(new CustomEvent("openfile", {detail: a.href}));
        return true;
    }

    /**
     * Double-clicking a command's input folds or unfolds its output.
     * @param {MouseEvent} e
     * @param {Command} c
     */
    toggleOutput(e, c) {
        if ((/** @type {Element} */ (e.target)).closest(".markers")) return;
        // The double-click also selected a word; that's not what it was for.
        getSelection()?.removeAllRanges();
        c.output.toggleCollapsed();
        this.requestUpdate();
    }

    updated() {
        const session = this.session;
        // The prompt takes the focus once it's drawn: but not from outside
        // the page, if that's in something else, such as an editor.
        if (!this.drawn && !this.starting) {
            this.drawn = true;
            if (document.hasFocus() && !this.behind && !elsewhere()) this.prompt.focus();
        }
        // Tick the running command's duration.
        if (session.running && !this.ticker) {
            this.ticker = setInterval(() => this.requestUpdate(), 1000);
        } else if (!session.running && this.ticker) {
            clearInterval(this.ticker);
            this.ticker = 0;
        }
        // A program reading keys shows its own cursor, in its output.
        const cursorIn = session.raw ? session.running?.output ?? null : null;
        if (cursorIn !== this.cursorIn) this.cursorIn?.setCursor(false);
        cursorIn?.setCursor(true);
        this.cursorIn = cursorIn;
        this.followScreen();
        this.followMode();
    }

    /**
     * A program's full screen takes the view, held at its top, until the
     * user scrolls away; and the size, once xterm.js can measure it.
     */
    followScreen() {
        const session = this.session;
        const screen = session.running?.output.screen ?? null;
        if (screen !== this.screen) {
            this.screen = screen;
            if (screen) {
                // One window answers the program, but any may use the mouse.
                screen.onData = (data) => {
                    if (session.active || /^\x1b\[[<M]/.test(data)) session.input(data);
                };
                // Clicking it (to select, or for the program's mouse) keeps
                // keys going to the raw input.
                screen.el.addEventListener("focusin", () => this.focusInput());
                this.scroller.hold(/** @type {Command} */ (session.running));
                screen.ready.then(() => {
                    this.scroller.sendSize();
                    // It has its height now, and the browser may have
                    // scrolled to keep what was in view there.
                    this.scroller.follow();
                });
            } else {
                this.scroller.toEnd();
            }
        }
        // The size isn't sent again as the program leaves its full screen, but
        // once it ends: nano, resized, leaves it and takes it again, and would
        // for ever if that resized it.
        const sizedFor = session.running?.output.hadScreen ? session.running : null;
        if (sizedFor !== this.sizedFor) {
            this.sizedFor = sizedFor;
            this.scroller.sendSize();
        }
    }

    /**
     * The input follows the mode: the password field while there is one,
     * and the prompt when it goes, or when a program starts or stops
     * reading. But not away from a selected command or the find bar.
     */
    followMode() {
        const session = this.session;
        const modeChanged = session.mode !== this.lastMode;
        this.lastMode = session.mode;
        const lost = this.hadSecret && !session.secret;
        this.hadSecret = session.secret;
        const reading = this.selection.selected || this.finder.open || elsewhere();
        if (session.raw && modeChanged) {
            // What was typed before the program started reading keys, it
            // gets now, as a terminal would have sent it.
            const pending = this.prompt.state.doc.toString();
            if (pending) {
                session.input(pending);
                this.prompt.dispatch({changes: {from: 0, to: pending.length, insert: ""}});
            }
        }
        if (session.raw) {
            if (modeChanged && !reading) this.focusInput();
        } else if (session.secret) {
            if (!elsewhere()) /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"))?.focus();
        } else if (lost || modeChanged && !this.prompt.hasFocus && !reading) {
            this.prompt.focus();
        }
    }

    /**
     * Whether the first shell hasn't started yet: the window opens as the
     * app connects (to a host over ssh, say), and the console is drawn once
     * there's a shell.
     */
    get starting() {
        const {state, commands} = this.session;
        return state.is === "starting" && commands.length === 0;
    }

    render() {
        const session = this.session;
        return html`
            ${this.finder.render()}
            <div class="cells" @click=${this.clickCells} @auxclick=${this.clickLink}>
                ${this.starting ? this.renderStarting() : html`
                    <div class="commands" role="tree" aria-label="Commands"
                        @keydown=${(/** @type {KeyboardEvent} */ e) => this.selection.key(e)}
                        @focusout=${(/** @type {FocusEvent} */ e) => this.selection.blur(e)}>
                        ${session.commands.map((c) => this.renderCommand(c))}
                    </div>
                    ${this.renderPrompt()}
                    <div class="spacer" aria-hidden="true"></div>`}
                <span class="measure" aria-hidden="true">0000000000</span>
            </div>`;
    }

    /** What's there till the first shell starts: where it's connecting, or why it can't. */
    renderStarting() {
        const to = this.connectingTo;
        const {state} = this.session;
        const problem = state.is === "starting" && state.problem;
        return html`<div class="starting" role="status">
            <div>${to ? `Connecting to ${to}…` : "Starting…"}</div>
            ${problem ? html`<div class="problem">${problem}</div><div>Trying again…</div>` : nothing}
        </div>`;
    }

    /** @param {Command} c */
    renderCommand(c) {
        if (!c.isCommand) return c.output.el; // the shell's own output
        let inputView = this.inputViews.get(c);
        if (!inputView) {
            inputView = highlighted(c.input);
            this.inputViews.set(c, inputView);
        }
        const selected = c === this.selection.selected;
        const hasOutput = c.output.foldable.length > 0;
        // A tree item: only the selected one takes the focus (by script), so
        // clicking into output to select text doesn't select its command.
        // Its input row (renderPrompt) follows it, as part of it.
        const feeding = !c.done && (c.slow || this.session.waiting);
        return html`<div class="command ${c.done || !c.slow ? "" : "running"} ${feeding ? "feeding" : ""} ${ending(c)} ${selected ? "selected" : ""}" data-id=${c.id}
                role="treeitem" aria-selected=${selected ? "true" : "false"} tabindex=${selected ? "-1" : nothing}
                aria-expanded=${hasOutput ? String(!c.output.collapsed) : nothing} aria-label=${c.input}>
            <div class="cell input" @dblclick=${(/** @type {MouseEvent} */ e) => this.toggleOutput(e, c)}>
                <span class="gutter">${inputIcon}</span>
                <div class="body">${inputView}</div>
                ${this.renderMarkers(c)}
            </div>
            ${c.output.el}
            ${c.pager?.state === "closed" ? infoRow(`Stopped reading after ${c.pager.lines.toLocaleString()} lines`) : nothing}
            ${c.opened.map((url) => infoRow(html`Opened in your browser: <a class="link web" href=${url} target="_blank" rel="noopener noreferrer">${url}</a>`))}
            ${c.done && c.exitCode && c.exitCode !== -1 ? infoRow(endedHow(c.exitCode)) : nothing}
        </div>`;
    }

    /**
     * Status markers on the right of a command's input, shown on hover, while
     * it runs, and while it's selected: exit status, duration, the directory
     * it ran in (in full on hover), time, and copy or stop.
     * @param {Command} c
     */
    renderMarkers(c) {
        const started = new Date(c.startedAt);
        const time = html`<span class="dir" title=${c.dir}>${baseName(c.dir)}</span>
            <span class="time" title=${DATE_TIME.format(started)}>${TIME.format(started)}</span>`;
        const refer = this.refers && this.session.log ? html`<button class="icon refer" title="Copy for an agent: a reference, with which one on this host can read the command and its output" aria-label="Copy for an agent"
            @click=${() => this.copyReference(c)}>${referIcon}</button>` : nothing;
        if (!c.done) {
            return html`<span class="markers">
                <span class="duration">${formatDuration(Date.now() - c.startedAt)}</span>
                ${time}
                ${refer}
                <button class="icon stop" @click=${() => {
                    this.session.stop();
                    this.prompt.focus();
                }} ?disabled=${c.stopping}
                    title=${c.stopping ? "Stopping…" : "Stop: signal the program to end (SIGINT, then SIGTERM, then SIGKILL) until it does. Ctrl-C only sends ^C, which programs may ignore."}
                    aria-label="Stop">${stopIcon}</button>
            </span>`;
        }
        const code = c.exitCode;
        return html`<span class="markers">
            ${code === undefined || code === -1 ? nothing : code === 0
                ? html`<span class="exit ok" title="Exit status 0">✓</span>`
                : html`<span class="exit failed" title=${`Exit status ${code}`}>${code}</span>`}
            ${c.endedAt === undefined ? nothing
                : html`<span class="duration" title="Duration">${formatDuration(c.endedAt - c.startedAt)}</span>`}
            ${time}
            ${refer}
            ${this.askAbout ? html`<button class="icon ask" title="Ask the agent about this" aria-label="Ask the agent about this"
                @click=${() => this.askAbout?.(c)}>${askIcon}</button>` : nothing}
            <button class="icon" title="Copy command and output" aria-label="Copy command and output"
                @click=${() => this.copy(c)}>${copyIcon}</button>
        </span>`;
    }

    renderPrompt() {
        const session = this.session;
        if (session.ended || session.state.is === "away") {
            return infoRow(session.why);
        }
        // Input to a command, until it's run a while, looks like the prompt.
        const command = session.running;
        const running = Boolean(command && (command.slow || session.waiting));
        if (session.secret) {
            return html`
                <div class="cell current stdin prompting">
                    <span class="gutter">${inputIcon}</span>
                    <form class="body" @submit=${this.submitSecret}>
                        ${command?.output.promptEl}
                        <input class="secret-input" type="password" autocomplete="off" autofocus
                            aria-label="Hidden input for the running command">
                    </form>
                </div>`;
        }
        if (session.raw && command) {
            // Keys go to the program as they're typed, from a field that
            // takes them but shows nothing: the program shows what it likes,
            // and its cursor, in its output, is where typing goes.
            const name = command.job?.name ?? "the program";
            return html`
                <div class="cell current raw">
                    <textarea class="raw-input" aria-label=${`Keys for ${name}`} rows="1"
                        autocapitalize="off" autocomplete="off" spellcheck="false" writingsuggestions="false"
                        @keydown=${this.rawKey} @input=${this.rawInput} @compositionend=${this.rawInput}></textarea>
                </div>`;
        }
        const dir = session.folder;
        // A paged command is waiting on the reader: it says so, held in view
        // at the bottom, wherever the reading is.
        const paused = running && command ? paging(command) : false;
        const stuck = (!running || paused) && this.scroller.promptStuck;
        return html`
            <div class="cell current ${running ? "stdin" : "idle"} ${paused ? "paused" : ""} ${session.prompting ? "prompting" : ""} ${stuck ? "stuck" : ""}"
                title=${running ? "Input to the running command. Ctrl-C interrupts, Ctrl-D sends EOF, Ctrl-Z suspends." : ""}>
                <span class="gutter">${paused ? pausedIcon : running ? inputIcon : html`<span class="dir" title=${session.dir}><bdi>${dir}</bdi></span>${inputIcon}`}</span>
                <div class="body">${paused
                    ? html`<span class="paused-note">Paused · more output loads as you read</span>`
                    : command ? command.output.promptEl : nothing}${this.prompt.dom}${running ? nothing : this.renderState()}</div>
            </div>`;
    }

    /** The shell's state, at the right of its prompt. */
    renderState() {
        const shown = this.session.status.filter((st) => this.promptShows.includes(st.name));
        if (!shown.length) return nothing;
        return html`<span class="states">${shown.map((st) => html`<span title=${st.name}>${stateIcon(st)}${st.text}</span>`)}</span>`;
    }
}

/**
 * A row of the console's own, about the output above it.
 * @param {unknown} content
 */
function infoRow(content) {
    return html`<div class="cell info"><span class="gutter"></span><div class="body">${content}</div></div>`;
}

/**
 * Whether an event's target is the raw input.
 * @param {EventTarget | null} target
 */
export function isRawInput(target) {
    return target instanceof HTMLElement && target.classList.contains("raw-input");
}

/**
 * Whether a key in the raw input goes to the program, not the app. Every
 * key does, as in a terminal emulator, so Ctrl-C is ^C and Ctrl-V is ^V;
 * but Cmd on a Mac and Ctrl-Shift, which are the app's; Windows' window
 * keys; and Ctrl-\, which stops the program. A program reading keys often
 * has the terminal's signals off, so that ^C and ^\ reach it as
 * characters: Ctrl-\ is what's sure to end it.
 * @param {KeyboardEvent} e
 */
export function forProgram(e) {
    return !(e.metaKey || e.ctrlKey && (e.shiftKey || e.key === "\\") || WINDOW_KEYS.some((k) => matches(e, k)));
}

/** Windows' own keys for a window, which no program gets: see keymap.js. */
const WINDOW_KEYS = MAC ? [] : ["Alt-F4", "Alt-Space"];

/** 128 and SIGSTOP or SIGTSTP (^Z), by macOS's numbers and Linux's. */
const SUSPENDED = [145, 146, 147, 148];

/**
 * What a nonzero exit status says.
 * @param {number} code
 */
function endedHow(code) {
    if (code === 130) return "interrupted";
    return SUSPENDED.includes(code) ? "suspended" : `exit ${code}`;
}

/**
 * How a finished command ended, as a class: "failed" for a nonzero exit,
 * "interrupted" if it was stopped (^C, ^Z, Stop) or lost with its shell, which
 * aren't failures of the command; "" otherwise.
 * @param {Command} c
 */
function ending(c) {
    const code = c.exitCode;
    if (code === undefined || code === 0) return "";
    if (code === 130 || code === -1 || c.stopping || SUSPENDED.includes(code)) return "interrupted";
    return "failed";
}

customElements.define("rag-console", ConsoleElement);
