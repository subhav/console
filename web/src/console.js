/**
 * <rag-console>: the list of command cells plus the prompt.
 *
 * @typedef {import("./protocol").Update} Update
 * @typedef {import("./protocol").Stream} Stream
 */
import {LitElement, html, nothing} from "lit";
import {Connection} from "./connection.js";
import {createPrompt, highlighted} from "./editor.js";
import {OutputView} from "./output.js";
import {findIn, MAX_MATCHES} from "./find.js";
import {dispatch, MAC} from "./keys.js";
import {bindings} from "./keymap.js";

/** What find skips: the prompt, controls, and notes that aren't output. */
/** How long a command runs before it shows as running. */
const SLOW_MS = 200;
/**
 * How long a running command's output and terminal mode must stay still
 * before it counts as waiting for input. A progress loop that writes and
 * reads with a timeout (read -t) keeps changing both, and isn't.
 */
const QUIET_MS = SLOW_MS;
const FIND_SKIP = ".cell.current, .cell.info, .markers, .gutter, .measure, .expand, .omitted, [hidden]";

/**
 * A command and its output. Mutable: output arrives in many small pieces,
 * and the OutputView updates its own DOM, so Lit only re-renders the list
 * when a command is added or finishes.
 */
class Command {
    /**
     * @param {number} id 0 for output of the shell between commands
     * @param {string} input
     * @param {OutputView} output
     */
    constructor(id, input, output) {
        this.id = id;
        this.input = input;
        this.output = output;
        /** @type {HTMLElement | null} highlighted input, made once */
        this.inputView = id === 0 ? null : highlighted(input);
        this.done = id === 0;
        /** @type {number | undefined} */
        this.exitCode = undefined;
        /** @type {{pgid: number, name?: string} | null} foreground job, while running */
        this.job = null;
        /** Set once the user asked to stop it. */
        this.stopping = false;
        /** When it was sent, and when its exit arrived, in ms (client clock). */
        this.startedAt = Date.now();
        /** @type {number | undefined} */
        this.endedAt = undefined;
        /**
         * @type {{state: PagerState, lines: number} | null} its output's
         *     reading, if it went to the pager
         */
        this.pager = null;
        /** Running long enough to show as running (see SLOW_MS). */
        this.slow = false;
    }
}

/**
 * @typedef {"open" | "paused" | "reading" | "end" | "closed"} PagerState
 *     the server's states, and "reading": asked for more, not yet paused
 */

/** @param {Command} c whether its pager may still read more */
function paging(c) {
    return c.pager !== null && ["open", "paused", "reading"].includes(c.pager.state);
}

/** How long a note shows in the status bar. */
const NOTICE_MS = 2000;

/**
 * Whether the key comes with text selected: in a text field, or on the page.
 * @param {KeyboardEvent} e
 */
function textSelected(e) {
    const t = e.target;
    return t instanceof HTMLInputElement ? t.selectionStart !== t.selectionEnd : !getSelection()?.isCollapsed;
}

/** A line of output, in px (13px * 1.45, from app.css). */
const LINE = 19;

/** The least room kept below the prompt, as a fraction of the view's height. */
const RESERVE = 0.25;

/**
 * Where a match is on screen. Inside a block content-visibility skips, the
 * block's place stands in.
 * @param {import("./find.js").Match} m
 */
function matchRect(m) {
    try {
        const range = document.createRange();
        range.setStart(m.range.startContainer, m.range.startOffset);
        range.setEnd(m.range.endContainer, m.range.endOffset);
        const r = range.getBoundingClientRect();
        if (r.height) return r;
    } catch {
        // The output changed under it.
    }
    // In collapsed output, the chip stands for it.
    const el = m.range.startContainer.parentElement;
    return (el?.closest(".cell.collapsed") ?? el?.closest(".block") ?? el ?? document.body).getBoundingClientRect();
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
const stopIcon = html`<svg viewBox="0 0 16 16" width="11" height="11" aria-hidden="true"><rect x="3" y="3" width="10" height="10" rx="1" fill="currentColor"/></svg>`;

export class ConsoleElement extends LitElement {
    // No decorators: reactive properties are declared statically, and fields
    // are assigned in the constructor. (A native class field would shadow
    // Lit's accessor and silently break re-rendering.)
    static properties = {
        connected: {state: true},
        closed: {state: true},
        dir: {state: true},
        shellName: {state: true},
        mode: {state: true},
    };

    constructor() {
        super();
        /** @type {Command[]} mutated in place; call requestUpdate() after */
        this.commands = [];
        this.connected = false;
        /** @type {number | null} exit code once the shell has exited */
        this.closed = null;
        this.dir = "";
        this.shellName = "";
        this.mode = {echo: true, canonical: true};
        /** When the running command last wrote or changed the mode. */
        this.stirredAt = 0;
        /** Whether the running command waits for line input; see settle. */
        this.waiting = false;
        this.settleTimer = 0;

        this.nextId = 1;
        this.lastCols = 0;
        this.lastRows = 0;
        /** Whether to keep the view scrolled to the bottom as output arrives. */
        this.following = true;
        /** @type {number | null} after Ctrl-L, where the view's top was put */
        this.clearedAt = null;
        /** @type {Command | null} the command Ctrl-Up and Ctrl-Down moved to */
        this.selected = null;
        /**
         * @type {Command | null} a paged command kept at the top of the view
         *     while its output grows, until the user scrolls
         */
        this.anchor = null;
        /** Where follow() last scrolled the view, to tell the user's scrolling apart. */
        this.scrolledTo = -1;
        /** Whether the shell's prompt is held at the bottom, scrolled up past. */
        this.promptStuck = false;
        /** Counts changes to the output, so find knows when its matches are stale. */
        this.outputVersion = 0;
        this.renderedCommands = 0;
        /** Until the running command shows as running; see willUpdate. */
        this.slowTimer = 0;
        /** Whether the password field was there at the last update. */
        this.hadSecret = false;
        /** A note in the status bar, like "Copied", until noticeTimer. */
        this.notice = "";
        this.noticeTimer = 0;
        /** The find bar (Ctrl-F). */
        this.search = {
            open: false,
            query: "",
            /** @type {import("./find.js").Match[]} */
            matches: [],
            current: -1,
            /** outputVersion when matches were found */
            version: -1,
            /** @type {number | null} the command whose pager is searching on */
            waiting: null,
            /** @type {Command | null} the command whose pager last found nothing */
            notFound: null,
            wrapped: false,
            timer: 0,
        };
        /** Interval that re-renders while a command runs, for its duration. */
        this.ticker = 0;
        /** @type {string[]} the shell's history, oldest first, plus commands run since */
        this.history = [];
        /** @type {Map<number, (c: import("./editor.js").Completions) => void>} waiting completion requests */
        this.completing = new Map();
        this.nextRequest = 1;
        this.conn = new Connection();
        this.prompt = createPrompt({
            onSubmit: (text) => this.submit(text),
            onEOF: () => {
                if (!this.running) return false;
                this.conn.send({type: "input", data: "\x04"});
                return true;
            },
            // While a command runs, the prompt is its input: no shell history,
            // and completion only from a program reading keys, which the
            // server completes in if it's waiting in readline.
            history: () => (this.running ? [] : this.history),
            complete: (before) => {
                if (!this.connected || (this.running && this.mode.canonical)) return Promise.resolve(null);
                const id = this.nextRequest++;
                this.conn.send({type: "complete", id, command: before});
                return new Promise((resolve) => this.completing.set(id, resolve));
            },
        });
        this.resizeObserver = new ResizeObserver(() => {
            this.sendSize();
            this.follow();
        });
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    /** The command that hasn't finished yet, if any. */
    get running() {
        return this.commands.find((c) => !c.done);
    }

    /**
     * Whether the running command seems to be asking for something: waiting
     * for input after a prompt ("Name: ", "Continue? [Y/n] ") or with echo
     * off (a password). Only then is the input highlighted: plenty of
     * commands run a while, waiting on nothing the user could type.
     */
    get prompting() {
        return this.waiting && (!this.mode.echo || Boolean(this.running?.output.promptEl.textContent));
    }

    /** Password prompts get a masked field instead of the editor. */
    get secret() {
        return this.waiting && !this.mode.echo;
    }

    /** @param {boolean} isShell */
    newOutput(isShell) {
        return new OutputView({isShell, rows: this.lastRows || 24, onFold: () => this.requestUpdate(), onRender: () => {
            this.outputVersion++;
            this.follow();
            this.findLater();
        }});
    }

    /**
     * Keeps the end of the output in view, terminal-style. A spacer after the
     * prompt keeps some room below it, at least RESERVE of the view. After
     * Ctrl-L the spacer also fills the rest of the view below where it put
     * the prompt, so the view stays put while output fills it, and follows
     * once it's full. Scrolling up stops following until back at the bottom.
     */
    follow() {
        const cells = /** @type {HTMLElement | null} */ (this.querySelector(".cells"));
        const spacer = /** @type {HTMLElement | null} */ (this.querySelector(".spacer"));
        if (!cells || !spacer) return;
        const reserve = Math.round(cells.clientHeight * RESERVE);
        let height = reserve;
        if (this.clearedAt !== null) {
            height = Math.max(reserve, this.clearedAt + cells.clientHeight - spacer.offsetTop);
            if (height === reserve) this.clearedAt = null; // filled: back to following
        }
        spacer.style.height = `${height}px`;
        if (this.anchor) {
            const el = this.commandEl(this.anchor);
            if (el) this.scrollCells(el.offsetTop); // or as far as there is
        } else if (this.following) {
            this.scrollCells(cells.scrollHeight);
        }
        this.markStuck();
    }

    /** @param {number} top */
    scrollCells(top) {
        const cells = /** @type {HTMLElement} */ (this.querySelector(".cells"));
        cells.scrollTop = top;
        this.scrolledTo = cells.scrollTop;
    }

    /** @param {Command} c */
    commandEl(c) {
        return /** @type {HTMLElement | null} */ (this.querySelector(`.command[data-id="${c.id}"]`));
    }

    /**
     * Paged output is read as the view nears its end: within two screens,
     * three more screens are read.
     */
    readAhead() {
        const c = this.commands.find((c) => c.pager?.state === "paused");
        const el = c && this.commandEl(c);
        const cells = /** @type {HTMLElement | null} */ (this.querySelector(".cells"));
        if (!c?.pager || !el || !cells) return;
        // Measure what has been read, not what the next frame would show.
        c.output.flush();
        const below = el.offsetTop + el.offsetHeight - (cells.scrollTop + cells.clientHeight);
        if (below > 2 * cells.clientHeight) return;
        c.pager.state = "reading";
        this.conn.send({type: "pager", id: c.id, action: "more", lines: 3 * (this.lastRows || 24)});
    }

    /**
     * Ctrl-L: like clear in a terminal, but nothing is lost: scrolls so the
     * prompt, or the running command, is at the top of the view.
     */
    clear() {
        const top = this.running ? [...this.querySelectorAll(".command")].at(-1) : this.querySelector(".cell.current");
        if (!(top instanceof HTMLElement)) return;
        this.clearedAt = top.offsetTop;
        this.following = true;
        this.anchor = null;
        this.follow();
    }

    /**
     * Copies a command and its output, as a transcript.
     * @param {Command} c
     */
    copy(c) {
        navigator.clipboard.writeText(`$ ${c.input}\n${c.output.text()}`.trimEnd() + "\n")
            .then(() => this.note("Copied the command and its output"), () => this.note("Couldn't copy"));
    }

    /**
     * Says something briefly in the status bar: feedback for an action
     * with nothing else to show for it.
     * @param {string} text
     */
    note(text) {
        this.notice = text;
        clearTimeout(this.noticeTimer);
        this.noticeTimer = setTimeout(() => {
            this.notice = "";
            this.requestUpdate();
        }, NOTICE_MS);
        this.requestUpdate();
    }

    /** Commands proper, without the shell's output between them. */
    get commandList() {
        return this.commands.filter((c) => c.inputView);
    }

    /**
     * Ctrl-Up and Ctrl-Down, and Up and Down while a command is selected:
     * selects the command before or after the selected one (from the prompt,
     * the last command). Past the last command, back to the prompt.
     * @param {number} by -1 or 1
     */
    navigate(by) {
        const commands = this.commandList;
        const i = this.selected ? commands.indexOf(this.selected) : commands.length;
        const next = commands[Math.max(0, i + by)];
        if (next) this.select(next);
        else this.unselect(true);
    }

    /**
     * Selects a command: it takes the keyboard focus, for commandKey, and is
     * scrolled to the top of the view.
     * @param {Command} c
     */
    select(c) {
        // Focus first: a re-render removing the old command's tabindex while
        // it has the focus would blur it, and blurring unselects.
        const el = this.commandEl(c);
        if (!el) return;
        el.tabIndex = -1;
        el.focus({preventScroll: true});
        this.selected = c;
        // A paged command keeps its place at the top as its output comes in.
        if (this.anchor !== c) this.anchor = null;
        this.following = false;
        this.requestUpdate();
        this.scrollToCommand(el, true);
    }

    /**
     * Back to the prompt, and with follow, to the end of the output.
     * @param {boolean} follow
     */
    unselect(follow) {
        this.selected = null;
        this.requestUpdate();
        this.prompt.focus();
        if (follow) {
            this.following = true;
            this.anchor = null;
            this.follow();
        }
    }

    /**
     * Scrolls a command's top into view: to the top of the view if always,
     * otherwise only if it's above it.
     * @param {HTMLElement} el
     * @param {boolean} always
     */
    scrollToCommand(el, always) {
        const cells = /** @type {HTMLElement} */ (this.querySelector(".cells"));
        if (always || el.offsetTop < cells.scrollTop) this.scrollCells(el.offsetTop);
    }

    /**
     * Keys while a command is selected: moving between commands, folding,
     * and reading within its output.
     * @param {KeyboardEvent} e
     */
    commandKey(e) {
        const c = this.selected;
        const el = c && this.commandEl(c);
        if (!c || !el || e.target !== el) return;
        /**
         * @param {boolean} collapsed
         * @param {boolean} all every command's output, not just c's
         */
        const fold = (collapsed, all) => {
            for (const target of all ? this.commandList : [c]) target.output.setCollapsed(collapsed);
            this.requestUpdate();
            this.scrollToCommand(el, all);
        };
        /** @param {"line+" | "line-" | "page+" | "page-" | "top" | "bottom"} how */
        const read = (how) => () => this.scrollOutput(el, how);
        const commands = this.commandList;
        dispatch(e, bindings("selection", {
            lineDown: read("line+"),
            lineUp: read("line-"),
            pageDown: read("page+"),
            pageUp: read("page-"),
            top: read("top"),
            bottom: read("bottom"),
            first: () => this.select(/** @type {Command} */ (commands[0])),
            last: () => this.select(/** @type {Command} */ (commands.at(-1))),
            fold: () => fold(true, false),
            unfold: () => fold(false, false),
            foldAll: () => fold(true, true),
            unfoldAll: () => fold(false, true),
            find: () => this.openFind(),
            // Back to the prompt, and to the end, unless that would read on
            // through paged output.
            unselect: () => this.unselect(!this.commands.some(paging)),
        }));
    }

    /**
     * Scrolls the view within a command's output: by a line or a page, or to
     * its top or bottom. Paged output reads on as the view nears its end.
     * @param {HTMLElement} el the command
     * @param {"line+" | "line-" | "page+" | "page-" | "top" | "bottom"} how
     */
    scrollOutput(el, how) {
        const cells = /** @type {HTMLElement} */ (this.querySelector(".cells"));
        // What covers the view: the command's input, stuck at the top, and
        // the shell's prompt, stuck at the bottom.
        const input = /** @type {HTMLElement | null} */ (el.querySelector(":scope > .cell.input"));
        const prompt = /** @type {HTMLElement | null} */ (this.querySelector(".cell.current.idle, .cell.current.paused"));
        const view = cells.clientHeight - (prompt?.offsetHeight ?? 0);
        const min = el.offsetTop;
        const max = Math.max(min, el.offsetTop + el.offsetHeight - view);
        // A page keeps a line of the last in view.
        const page = Math.max(LINE, view - (input?.offsetHeight ?? 0) - LINE);
        let top = cells.scrollTop;
        if (how === "line+") top += LINE;
        else if (how === "line-") top -= LINE;
        else if (how === "page+") top += page;
        else if (how === "page-") top -= page;
        else if (how === "top") top = min;
        else top = max;
        this.anchor = null;
        this.following = false;
        cells.scrollTop = Math.min(max, Math.max(min, top));
    }

    /**
     * Leaving the selected command (clicking elsewhere, Tab) unselects it.
     * @param {FocusEvent} e
     */
    commandBlur(e) {
        const to = /** @type {Element | null} */ (e.relatedTarget);
        if (this.selected && !to?.closest(".command")) {
            this.selected = null;
            this.requestUpdate();
        }
    }

    /** Marks the input of the command scrolled partly out of view as stuck. */
    markStuck() {
        const cells = /** @type {HTMLElement} */ (this.querySelector(".cells"));
        const top = cells.scrollTop;
        for (const el of this.querySelectorAll(".command")) {
            const command = /** @type {HTMLElement} */ (el);
            const stuck = command.offsetTop < top && command.offsetTop + command.offsetHeight > top;
            command.querySelector(":scope > .cell.input")?.classList.toggle("stuck", stuck);
        }
        // The prompt is sticky, so where it would be is where the spacer
        // after it starts.
        const spacer = /** @type {HTMLElement | null} */ (this.querySelector(".spacer"));
        const promptStuck = Boolean(spacer) && /** @type {HTMLElement} */ (spacer).offsetTop > top + cells.clientHeight + 1;
        if (promptStuck !== this.promptStuck) {
            this.promptStuck = promptStuck;
            this.requestUpdate();
        }
    }

    /**
     * A click in the empty space below the prompt focuses it, unless it ends
     * a text selection.
     * @param {MouseEvent} e
     */
    clickCells(e) {
        const target = /** @type {HTMLElement} */ (e.target);
        if (this.clickLink(e)) return;
        if (!target.matches(".cells, .spacer") || !window.getSelection()?.isCollapsed) return;
        const secret = /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"));
        if (secret) secret.focus();
        else this.prompt.focus();
    }

    /**
     * A click on a file link from output (OSC 8) asks the server to open the
     * file, as a file manager would: the browser won't open file:// links.
     * @param {MouseEvent} e
     */
    clickLink(e) {
        const a = /** @type {HTMLElement} */ (e.target).closest("a.link.file");
        if (!(a instanceof HTMLAnchorElement)) return false;
        e.preventDefault();
        if (e.button > 1) return true;
        this.conn.send({type: "open", uri: a.href});
        const name = decodeURIComponent(a.pathname.split("/").filter(Boolean).at(-1) ?? a.pathname);
        this.note(`Opening ${name}…`);
        return true;
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        window.removeEventListener("keydown", this.globalKey, true);
    }

    /**
     * Keys that work everywhere: at the prompt, in the password field, on a
     * selected command, in the find bar, or with the focus nowhere.
     * @param {KeyboardEvent} e
     */
    globalKey = (e) => {
        if (e.isComposing) return;
        /** @param {number} by */
        const findStep = (by) => () => {
            if (!this.search.open || !this.search.query) return this.openFind();
            clearTimeout(this.search.timer);
            this.findStep(by);
        };
        dispatch(e, bindings("everywhere", {
            find: () => this.openFind(),
            findNext: findStep(1),
            findPrevious: findStep(-1),
            interrupt: (e) => this.interrupt(e),
            copy: (e) => this.copyKey(e),
            stop: () => (this.running ? this.stop(this.running) : false),
            previousCommand: () => this.navigate(-1),
            nextCommand: () => this.navigate(1),
            backToPrompt: () => this.backToPrompt(),
            down: () => this.scrollAnywhere(LINE),
            up: () => this.scrollAnywhere(-LINE),
        }));
    };

    /**
     * Ctrl-J and Ctrl-K are Down and Up. The prompt, a selected command and
     * the find bar move with them as they do with the arrows; anywhere else,
     * they scroll the view, and never reach the browser (Ctrl-J is Downloads).
     * @param {number} by px
     */
    scrollAnywhere(by) {
        const focus = document.activeElement;
        if (focus?.closest(".cm-editor, .command, .find")) return false;
        if (!focus?.matches(".secret-input")) {
            const cells = /** @type {HTMLElement} */ (this.querySelector(".cells"));
            cells.scrollTop += by;
        }
        return true;
    }

    /**
     * Ctrl-L: back to the prompt from wherever, and, like clear in a
     * terminal, it goes to the top of the view.
     */
    backToPrompt() {
        if (this.selected) this.unselect(false);
        const secret = /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"));
        if (secret) secret.focus();
        else this.prompt.focus();
        this.clear();
    }

    /**
     * Ctrl-C. Off a Mac, with text selected, it copies, as usual there.
     * Otherwise it interrupts the running command, or closes a finished
     * one's pager, or copies the focused command and its output.
     * @param {KeyboardEvent} e
     */
    interrupt(e) {
        if (!MAC && textSelected(e)) return false;
        if (this.running) {
            this.conn.send({type: "interrupt"});
            return true;
        }
        const c = this.focusedCommand();
        const paged = c && paging(c) ? c : this.commands.find(paging);
        if (paged) {
            this.conn.send({type: "pager", id: paged.id, action: "close"});
            return true;
        }
        if (!c) return false;
        this.copy(c);
        return true;
    }

    /**
     * Cmd-C, or Ctrl-Shift-C: copies the selected text, or else the focused
     * command and its output. Never interrupts.
     * @param {KeyboardEvent} e
     */
    copyKey(e) {
        if (textSelected(e)) {
            if (MAC) return false; // the browser's own Cmd-C
            document.execCommand("copy");
            return true;
        }
        const c = this.focusedCommand();
        if (!c) return false;
        this.copy(c);
        return true;
    }

    /** The selected command, if it has the focus (not the find bar, say). */
    focusedCommand() {
        const c = this.selected;
        return c && document.activeElement === this.commandEl(c) ? c : null;
    }

    connectedCallback() {
        super.connectedCallback();
        // Before anything else gets the key, wherever the focus is.
        window.addEventListener("keydown", this.globalKey, true);
        this.conn.addEventListener("open", () => {
            this.connected = true;
            this.sendSize();
        });
        this.conn.addEventListener("close", () => { this.connected = false; });
        this.conn.addEventListener("update", (e) => {
            this.apply(/** @type {CustomEvent<Update>} */ (e).detail);
        });
        this.conn.connect();
    }

    firstUpdated() {
        this.prompt.focus();
        const cells = /** @type {HTMLElement} */ (this.querySelector(".cells"));
        this.resizeObserver.observe(cells);
        cells.addEventListener("scroll", () => {
            // The user scrolled: let go of a paged command.
            if (this.anchor && Math.abs(cells.scrollTop - this.scrolledTo) > 1) {
                this.anchor = null;
                this.requestUpdate();
            }
            // Paged output isn't followed: it would read on without end.
            // Nor is anything while a command is selected: the user is reading.
            this.following = !this.commands.some(paging) && !this.selected
                && cells.scrollHeight - cells.scrollTop - cells.clientHeight < 4;
            this.markStuck();
            this.readAhead();
        });
    }

    /** Tells the server how many columns fit, so programs wrap and size bars to fit. */
    sendSize() {
        const cells = this.querySelector(".cells");
        const probe = this.querySelector(".measure");
        if (!cells || !probe || !this.connected) return;
        const {width, height} = probe.getBoundingClientRect();
        const charWidth = width / 10;
        const gutter = 32; // gutter column plus padding, from app.css
        const cols = Math.max(20, Math.floor((cells.clientWidth - gutter) / charWidth));
        const rows = Math.max(5, Math.floor(cells.clientHeight / height));
        if (cols !== this.lastCols || rows !== this.lastRows) {
            this.lastCols = cols;
            this.lastRows = rows;
            this.conn.send({type: "resize", cols, rows});
        }
    }

    /**
     * Enter in the prompt: run a command, or send a line to the running one.
     * @param {string} text
     */
    submit(text) {
        if (this.closed !== null) return;
        if (this.running) {
            this.conn.send({type: "input", data: text + "\n"});
            return;
        }
        if (text.trim() === "") return;
        const id = this.nextId++;
        if (this.history.at(-1) !== text) this.history.push(text);
        this.commands.push(new Command(id, text, this.newOutput(false)));
        this.stir();
        this.following = true;
        this.selected = null;
        this.anchor = null;
        // The server closes earlier pagers before running this.
        for (const c of this.commands) if (c.pager && paging(c)) c.pager.state = "closed";
        this.requestUpdate();
        this.conn.send({type: "run", id, command: text});
    }

    /** @param {Command} c */
    stop(c) {
        if (c !== this.running) return;
        c.stopping = true;
        this.conn.send({type: "stop"});
        this.requestUpdate();
    }

    /**
     * Status markers on the right of a command's input, shown on hover and
     * while it runs: exit status, duration, time, and copy or stop.
     * @param {Command} c
     */
    renderMarkers(c) {
        const started = new Date(c.startedAt);
        const time = html`<span class="time" title=${started.toLocaleString()}>${
            started.toLocaleTimeString([], {hour: "numeric", minute: "2-digit"})}</span>`;
        if (!c.done) {
            return html`<span class="markers">
                <span class="duration">${formatDuration(Date.now() - c.startedAt)}</span>
                ${time}
                <button class="icon stop" @click=${() => {
                    this.stop(c);
                    this.prompt.focus();
                }} ?disabled=${c.stopping}
                    title=${c.stopping ? "Stopping…" : "Stop: signal the program to end (SIGINT, then SIGTERM, then SIGKILL) until it does. Ctrl-C only sends ^C, which programs may ignore."}
                    aria-label="Stop">${stopIcon}</button>
            </span>`;
        }
        const code = c.exitCode;
        return html`<span class="markers">
            ${code === undefined ? nothing : code === 0
                ? html`<span class="exit ok" title="Exit status 0">✓</span>`
                : html`<span class="exit failed" title=${`Exit status ${code}`}>${code}</span>`}
            ${c.endedAt === undefined ? nothing
                : html`<span class="duration" title="Duration">${formatDuration(c.endedAt - c.startedAt)}</span>`}
            ${time}
            <button class="icon" title="Copy command and output" aria-label="Copy command and output"
                @click=${() => this.copy(c)}>${copyIcon}</button>
        </span>`;
    }

    /** What the status bar says is running: the foreground program, or the shell. */
    renderJob() {
        const job = this.running?.job;
        if (!job) return nothing;
        return job.pgid === 0
            ? html` · <span title="Bash is running a builtin, function or loop">running in bash</span>`
            : html` · <span title=${`Foreground process group ${job.pgid}`}>running ${job.name || `group ${job.pgid}`}</span>`;
    }


    /** @param {SubmitEvent} e */
    submitSecret(e) {
        e.preventDefault();
        const input = /** @type {HTMLInputElement} */ (this.querySelector(".secret-input"));
        this.conn.send({type: "input", data: input.value + "\n"});
        input.value = "";
    }

    /** @param {Update} u */
    apply(u) {
        switch (u.type) {
            case "hello":
                this.shellName = u.shell;
                this.setDir(u.dir);
                this.conn.send({type: "history"});
                return;
            case "history":
                // Commands run while it was on its way were run after bash
                // answered, so they follow.
                this.history = [...(u.entries ?? []), ...this.history];
                return;
            case "completions":
                this.completing.get(u.id)?.({word: u.word ?? "", items: u.items ?? []});
                this.completing.delete(u.id);
                return;
            case "output":
                if (u.id === 0) {
                    this.shellOutput().append(u.stream, u.data);
                } else {
                    this.find(u.id)?.output.append(u.stream, u.data);
                    this.stir();
                }
                return;
            case "exit":
                this.finish(u.id, u.code);
                this.setDir(u.dir);
                return;
            case "pager": {
                const c = this.find(u.id);
                if (!c) return;
                if (u.state === "found" || u.state === "notfound") {
                    this.findAnswered(c, u.state === "found");
                    return;
                }
                // Keep the command at the top of the view while it pages,
                // unless the user had scrolled away.
                if (u.state === "open" && this.following) this.anchor = c;
                // The first time it waits to be read, it's what to read: it
                // takes the keyboard, unless the user is typing.
                const read = u.state === "paused" && c.pager?.state === "open" && !this.selected
                    && this.prompt.hasFocus && this.prompt.state.doc.length === 0;
                c.pager = {state: u.state, lines: u.lines};
                if (read) this.updateComplete.then(() => this.select(c));
                this.following = false;
                this.requestUpdate();
                this.updateComplete.then(() => {
                    this.follow();
                    this.readAhead();
                });
                return;
            }
            case "screen":
                this.find(u.id)?.output.setFullScreen(u.alternate);
                return;
            case "job": {
                const c = this.find(u.id);
                if (c && !c.done) {
                    c.job = {pgid: u.pgid, name: u.name};
                    this.requestUpdate();
                }
                return;
            }
            case "mode":
                this.mode = {echo: u.echo, canonical: u.canonical};
                this.stir();
                return;
            case "closed":
                for (const resolve of this.completing.values()) resolve({word: "", items: []});
                this.completing.clear();
                this.closed = u.code;
                for (const c of this.commands) c.done = true;
                this.requestUpdate();
                return;
            case "error":
                if (u.id !== undefined) {
                    this.find(u.id)?.output.append("stderr", `console: ${u.message}\n`);
                    this.finish(u.id, -1);
                } else {
                    console.warn("server:", u.message);
                    this.note(u.message);
                }
                return;
            default:
                // Exhaustiveness check: tsc errors here if a case is missing.
                /** @type {never} */ const unreachable = u;
                return unreachable;
        }
    }

    /** @param {number} id */
    find(id) {
        return this.commands.find((c) => c.id === id);
    }

    /**
     * @param {number} id
     * @param {number} code
     */
    finish(id, code) {
        const c = this.find(id);
        if (!c) return;
        c.done = true;
        c.exitCode = code;
        c.endedAt = Date.now();
        c.job = null;
        c.output.flush();
        this.settle();
        this.requestUpdate();
    }

    /**
     * Output of the shell itself, between commands: the current shell block,
     * or a new one if a command ran since the last.
     */
    shellOutput() {
        let last = this.commands.at(-1);
        if (last?.id !== 0) {
            last = new Command(0, "", this.newOutput(true));
            this.commands.push(last);
            this.requestUpdate();
        }
        return last.output;
    }

    /** @param {string} dir */
    setDir(dir) {
        this.dir = dir;
        document.title = `${dir.split("/").at(-1) || "/"} - Console`;
    }

    /**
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

    /** @param {Command} c */
    renderCommand(c) {
        if (!c.inputView) return c.output.el; // the shell's own output
        const selected = c === this.selected;
        const hasOutput = c.output.foldable.length > 0;
        // A tree item: only the selected one takes the focus (by script), so
        // clicking into output to select text doesn't select its command.
        return html`<div class="command ${c.done || !c.slow ? "" : "running"} ${selected ? "selected" : ""}" data-id=${c.id}
                role="treeitem" aria-selected=${selected ? "true" : "false"} tabindex=${selected ? "-1" : nothing}
                aria-expanded=${hasOutput ? String(!c.output.collapsed) : nothing} aria-label=${c.input}>
            <div class="cell input" @dblclick=${(/** @type {MouseEvent} */ e) => this.toggleOutput(e, c)}>
                <span class="gutter">›</span>
                <div class="body">${c.inputView}</div>
                ${this.renderMarkers(c)}
            </div>
            ${c.output.el}
            ${this.renderPagerNote(c)}
            ${c.done && c.exitCode !== undefined && c.exitCode !== 0
                ? html`<div class="cell info"><span class="gutter"></span><div class="body">${
                    c.exitCode === 130 ? "interrupted" : `exit ${c.exitCode}`}</div></div>`
                : nothing}
        </div>`;
    }

    /** @param {Command} c */
    renderPagerNote(c) {
        const state = c.pager?.state;
        let note = "";
        if (state === "paused" || state === "reading") note = "More below…";
        else if (state === "closed") note = `Stopped reading after ${c.pager?.lines.toLocaleString()} lines`;
        else return nothing;
        return html`<div class="cell info"><span class="gutter"></span><div class="body">${note}</div></div>`;
    }

    renderPrompt() {
        if (this.closed !== null) {
            return html`<div class="cell info"><span class="gutter"></span><div class="body">Shell exited${
                this.closed ? ` (${this.closed})` : ""}.</div></div>`;
        }
        // Input to a command, until it's run a while, looks like the prompt.
        const running = Boolean(this.running && (this.running.slow || this.waiting));
        if (this.secret) {
            return html`
                <div class="cell current stdin prompting">
                    <span class="gutter">›</span>
                    <form class="body" @submit=${this.submitSecret}>
                        ${this.running?.output.promptEl}
                        <input class="secret-input" type="password" autocomplete="off" autofocus
                            aria-label="Hidden input for the running command">
                    </form>
                </div>`;
        }
        const dir = this.dir && (this.dir.split("/").at(-1) || "/");
        // A paged command is waiting on the reader: it says so, held in view
        // at the bottom, wherever the reading is.
        const paused = running && this.running ? paging(this.running) : false;
        const stuck = (!running || paused) && this.promptStuck;
        return html`
            <div class="cell current ${running ? "stdin" : "idle"} ${paused ? "paused" : ""} ${this.prompting ? "prompting" : ""} ${stuck ? "stuck" : ""}"
                title=${running ? "Input to the running command. Ctrl-C interrupts, Ctrl-D sends EOF." : ""}>
                <span class="gutter">${paused ? "⏸" : running ? "›" : html`<span class="dir" title=${this.dir}>${dir}</span> ›`}</span>
                <div class="body">${paused
                    ? html`<span class="paused-note">Paused · more output loads as you read</span>`
                    : this.running ? this.running.output.promptEl : nothing}${this.prompt.dom}</div>
            </div>`;
    }

    /** Opens the find bar, with the selected text if there's a short one. */
    openFind() {
        const s = this.search;
        const selected = window.getSelection()?.toString() ?? "";
        if (selected && !selected.includes("\n") && selected.length < 200) {
            s.query = selected;
            s.version = -1;
        }
        s.open = true;
        this.requestUpdate();
        this.updateComplete.then(() => {
            const input = /** @type {HTMLInputElement | null} */ (this.querySelector(".find input"));
            input?.focus();
            input?.select();
            if (s.version !== this.outputVersion) this.refreshFind(true);
        });
    }

    closeFind() {
        const s = this.search;
        s.open = false;
        s.matches = [];
        s.current = -1;
        s.version = -1;
        this.highlightMatches();
        this.requestUpdate();
        this.prompt.focus();
    }

    /** @param {Event} e */
    findInput(e) {
        const s = this.search;
        s.query = /** @type {HTMLInputElement} */ (e.target).value;
        s.notFound = null;
        clearTimeout(s.timer);
        s.timer = setTimeout(() => this.refreshFind(true), 120);
    }

    /** @param {KeyboardEvent} e */
    findKey(e) {
        /** @param {number} by */
        const step = (by) => () => {
            clearTimeout(this.search.timer);
            this.findStep(by);
        };
        dispatch(e, bindings("find", {
            next: step(1),
            previous: step(-1),
            close: () => this.closeFind(),
        }));
    }

    /**
     * Finds the query again. With jump, the current match becomes the first
     * one from the top of the view down, and is scrolled to; otherwise it
     * stays the same match as before, as output changes around it.
     * @param {boolean} jump
     */
    refreshFind(jump) {
        const s = this.search;
        const cells = /** @type {HTMLElement | null} */ (this.querySelector(".cells"));
        if (!cells) return;
        const before = s.matches[s.current]?.offset ?? -1;
        s.matches = s.query ? findIn(cells, s.query, FIND_SKIP) : [];
        s.version = this.outputVersion;
        s.wrapped = false;
        if (jump) {
            const top = cells.getBoundingClientRect().top;
            const i = s.matches.findIndex((m) => matchRect(m).bottom > top);
            this.goToMatch(i >= 0 ? i : s.matches.length - 1);
        } else {
            const i = s.matches.findIndex((m) => m.offset >= before);
            s.current = before < 0 ? -1 : i >= 0 ? i : s.matches.length - 1;
            this.highlightMatches();
            this.requestUpdate();
        }
    }

    /** While find is open, keeps its matches up to date as output arrives. */
    findLater() {
        const s = this.search;
        if (!s.open || s.timer) return;
        s.timer = setTimeout(() => {
            s.timer = 0;
            if (s.open && s.version !== this.outputVersion && s.waiting === null) this.refreshFind(false);
        }, 200);
    }

    /**
     * Enter and Shift-Enter in the find bar. Past the last match, a command's
     * paged output that hasn't all been read is searched on by the server,
     * as less's "/" would; otherwise find wraps around.
     * @param {number} by 1 or -1
     */
    findStep(by) {
        const s = this.search;
        if (!s.query || s.waiting !== null) return;
        if (s.version !== this.outputVersion) this.refreshFind(false);
        const n = s.matches.length;
        s.wrapped = false;
        if (by > 0 && s.current >= n - 1) {
            const c = this.commands.findLast(paging);
            if (c?.pager && s.notFound !== c) {
                s.waiting = c.id;
                c.pager.state = "reading";
                this.conn.send({type: "pager", id: c.id, action: "search", query: s.query});
                this.requestUpdate();
                return;
            }
            s.wrapped = n > 0;
            this.goToMatch(n ? 0 : -1);
        } else if (by < 0 && s.current <= 0) {
            s.wrapped = n > 0;
            this.goToMatch(n - 1);
        } else {
            this.goToMatch(s.current + by);
        }
    }

    /**
     * The server's answer to a search of c's paged output.
     * @param {Command} c
     * @param {boolean} found
     */
    findAnswered(c, found) {
        const s = this.search;
        if (s.waiting !== c.id) return;
        s.waiting = null;
        if (!found) {
            s.notFound = c;
            this.requestUpdate();
            return;
        }
        // What it read on the way is in; the match is the first after the
        // last one known.
        c.output.flush();
        const last = s.matches.at(-1)?.offset ?? -1;
        this.refreshFind(false);
        const i = s.matches.findIndex((m) => m.offset > last);
        this.goToMatch(i >= 0 ? i : s.matches.length - 1);
    }

    /** @param {number} i */
    goToMatch(i) {
        const s = this.search;
        s.current = i;
        this.highlightMatches();
        this.requestUpdate();
        const m = s.matches[i];
        const cells = /** @type {HTMLElement | null} */ (this.querySelector(".cells"));
        if (!m || !cells) return;
        // A block skipped by content-visibility has no layout inside until
        // it's on screen: bring it there, then place the match itself.
        const el = m.range.startContainer.parentElement;
        // Collapsed output still has its matches: landing on one unfolds it.
        el?.closest(".cell.collapsed")?.querySelector(":scope > .expand")?.dispatchEvent(new MouseEvent("click"));
        (el?.closest(".block") ?? el)?.scrollIntoView({block: "center"});
        requestAnimationFrame(() => {
            const r = matchRect(m);
            if (r.height) cells.scrollTop += r.top - cells.getBoundingClientRect().top - cells.clientHeight / 3;
        });
    }

    /** Highlights the matches, if the browser can (the CSS Custom Highlight API). */
    highlightMatches() {
        if (!("highlights" in CSS)) return;
        const s = this.search;
        CSS.highlights.delete("find");
        CSS.highlights.delete("find-current");
        if (!s.open || !s.matches.length) return;
        CSS.highlights.set("find", new Highlight(...s.matches.map((m) => m.range)));
        const current = s.matches[s.current];
        if (current) CSS.highlights.set("find-current", new Highlight(current.range));
    }

    renderFind() {
        const s = this.search;
        if (!s.open) return nothing;
        const n = s.matches.length;
        let status = "";
        if (s.waiting !== null) status = "Searching…";
        else if (s.query && n === 0 && !s.notFound) {
            status = this.commands.some(paging) ? "None read yet; Enter searches on" : "No matches";
        }
        else if (n) status = `${s.current + 1} of ${n.toLocaleString()}${n >= MAX_MATCHES ? "+" : ""}`;
        let note = "";
        if (s.notFound) {
            note = paging(s.notFound) ? "Not in the next 200,000 lines; Enter searches on" : "No more matches";
        } else if (s.wrapped) {
            note = "Wrapped";
        }
        return html`
            <div class="find" role="search">
                <input type="text" placeholder="Find in output" aria-label="Find in output" spellcheck="false"
                    .value=${s.query} @input=${this.findInput} @keydown=${this.findKey}>
                <span class="find-status" aria-live="polite">${status}${status && note ? " · " : ""}${note}</span>
                <button class="icon" title="Previous match (Shift+Enter)" aria-label="Previous match" @click=${() => this.findStep(-1)}>↑</button>
                <button class="icon" title="Next match (Enter)" aria-label="Next match" @click=${() => this.findStep(1)}>↓</button>
                <button class="icon" title="Close (Escape)" aria-label="Close find" @click=${this.closeFind}>✕</button>
            </div>`;
    }

    render() {
        return html`
            ${this.renderFind()}
            <div class="cells" @click=${this.clickCells} @auxclick=${this.clickLink}>
                <div class="commands" role="tree" aria-label="Commands"
                    @keydown=${this.commandKey} @focusout=${this.commandBlur}>
                    ${this.commands.map((c) => this.renderCommand(c))}
                </div>
                ${this.renderPrompt()}
                <div class="spacer" aria-hidden="true"></div>
                <span class="measure" aria-hidden="true">0000000000</span>
            </div>
            <div class="status">
                <span role="status">${this.notice ? html`<span class="notice">${this.notice}</span>` : nothing}${this.shellName || "…"}${this.renderJob()}${this.running && !this.mode.canonical
                    ? html` · <span title="This program reads keys directly; it may need a terminal, which isn't supported yet.">raw input</span>`
                    : nothing}</span>
                <span>${this.connected ? `Connected · ${this.dir}` : "Disconnected"}</span>
            </div>`;
    }

    /**
     * A command shows as running (input cell for it, stop button) only once
     * it's run SLOW_MS: most finish sooner, and would flash.
     */
    willUpdate() {
        const c = this.running;
        if (!c || c.slow || this.slowTimer) return;
        this.slowTimer = setTimeout(() => {
            this.slowTimer = 0;
            c.slow = true;
            this.requestUpdate();
        }, Math.max(0, c.startedAt + SLOW_MS - Date.now()));
    }

    /** The running command wrote, or changed the mode: it isn't waiting. */
    stir() {
        this.stirredAt = Date.now();
        this.settle();
    }

    /**
     * Works out whether the running command waits for line input: in
     * canonical mode, with output and mode still for QUIET_MS. Only then is
     * its partial line a prompt, and no echo a password.
     */
    settle() {
        const quietFor = Date.now() - this.stirredAt;
        const waiting = Boolean(this.running) && this.mode.canonical && quietFor >= QUIET_MS;
        if (!waiting && this.running && this.mode.canonical && !this.settleTimer) {
            this.settleTimer = setTimeout(() => {
                this.settleTimer = 0;
                this.settle();
            }, QUIET_MS - quietFor);
        }
        if (waiting !== this.waiting) {
            this.waiting = waiting;
            // Now, not in updated, so that render sees the prompt.
            this.running?.output.setInlinePrompt(waiting);
            this.requestUpdate();
        }
    }

    /** @param {import("lit").PropertyValues} changed */
    updated(changed) {
        // A command added is new text to find in. (Output counts itself.)
        if (this.commands.length !== this.renderedCommands) {
            this.renderedCommands = this.commands.length;
            this.outputVersion++;
            this.findLater();
        }
        // While a command reads lines, its prompt ("Name: ") goes in front of
        // the input. Programs in raw mode echo typing themselves.
        const running = this.running;
        for (const c of this.commands) c.output.setInlinePrompt(c === running && this.waiting);
        // Tick the running command's duration.
        if (running && !this.ticker) {
            this.ticker = setInterval(() => this.requestUpdate(), 1000);
        } else if (!running && this.ticker) {
            clearInterval(this.ticker);
            this.ticker = 0;
        }
        this.follow();
        // The input follows the mode: the password field while there is one,
        // and the prompt when it goes, or when a program starts or stops
        // reading. But not away from a selected command or the find bar.
        const lost = this.hadSecret && !this.secret;
        this.hadSecret = this.secret;
        if (this.secret) {
            /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"))?.focus();
        } else if (lost || changed.has("mode") && !this.prompt.hasFocus && !this.selected && !this.search.open) {
            this.prompt.focus();
        }
    }
}

customElements.define("rag-console", ConsoleElement);
