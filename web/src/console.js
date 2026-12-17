/**
 * <rag-console>: the list of command cells plus the prompt.
 *
 * The shell session's state is in a Session (session.js), which renders
 * nothing; this element draws it. What's only the view's is in controllers:
 * the Scroller (scroller.js), the Selection (selection.js)
 * and the find bar (find-bar.js).
 */
import {LitElement, html, nothing} from "lit";
import {Connection} from "./connection.js";
import {createPrompt, highlighted} from "./editor.js";
import {OutputView} from "./output.js";
import {dispatch, MAC} from "./keys.js";
import {bindings} from "./keymap.js";
import {Session, paging} from "./session.js";
import {Scroller} from "./scroller.js";
import {Selection} from "./selection.js";
import {Finder} from "./find-bar.js";

/** @typedef {import("./session.js").Command<OutputView>} Command */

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
    constructor() {
        super();
        this.conn = new Connection();
        /** @type {Session<OutputView>} */
        const session = this.session = new Session((r) => this.conn.send(r), {
            newOutput: (isShell) => new OutputView({
                isShell,
                rows: session.rows || 24,
                onFold: () => this.requestUpdate(),
                onRender: () => {
                    this.scroller.follow();
                    this.finder.outputChanged();
                },
            }),
            changed: () => this.requestUpdate(),
            pagerChanged: (c, from) => this.pagerChanged(c, from),
            searched: (c, found) => this.finder.answered(c, found),
            note: (message) => {
                console.warn("server:", message);
                this.note(message);
            },
        });
        this.scroller = new Scroller(this);
        this.selection = new Selection(this);
        this.finder = new Finder(this);
        /** A note in the status bar, like "Copied", until noticeTimer. */
        this.notice = "";
        this.noticeTimer = 0;
        /** Interval that re-renders while a command runs, for its duration. */
        this.ticker = 0;
        /** The mode at the last update, to tell when it changes. */
        this.lastMode = session.mode;
        /** Whether the password field was there at the last update. */
        this.hadSecret = false;
        /** @type {WeakMap<Command, HTMLElement>} each command's highlighted input, made once */
        this.inputViews = new WeakMap();
        this.prompt = createPrompt({
            onSubmit: (text) => this.submit(text),
            onEOF: () => session.input("\x04"),
            // While a command runs, the prompt is its input: no shell history,
            // and completion only from a program reading keys, which the
            // server completes in if it's waiting in readline.
            history: () => (session.running ? [] : session.history),
            complete: (before) => session.complete(before),
        });

        this.conn.addEventListener("open", () => {
            session.setConnected(true);
            this.scroller.sendSize();
        });
        this.conn.addEventListener("close", () => session.setConnected(false));
        this.conn.addEventListener("update", (e) => {
            session.apply(/** @type {CustomEvent<import("./protocol").Update>} */ (e).detail);
        });
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    connectedCallback() {
        super.connectedCallback();
        // Before anything else gets the key, wherever the focus is.
        window.addEventListener("keydown", this.globalKey, true);
        this.conn.connect();
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        window.removeEventListener("keydown", this.globalKey, true);
    }

    firstUpdated() {
        this.prompt.focus();
    }

    /** @param {Command} c */
    commandEl(c) {
        return /** @type {HTMLElement | null} */ (this.querySelector(`.command[data-id="${c.id}"]`));
    }

    /** Focuses where the user types: the password field if there is one, else the prompt. */
    focusInput() {
        const secret = /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"));
        if (secret) secret.focus();
        else this.prompt.focus();
    }

    /**
     * Keys that work everywhere: at the prompt, in the password field, on a
     * selected command, in the find bar, or with the focus nowhere.
     * @param {KeyboardEvent} e
     */
    globalKey = (e) => {
        if (e.isComposing) return;
        dispatch(e, bindings("everywhere", {
            find: () => this.finder.show(),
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
     * Ctrl-L: back to the prompt from wherever, and, like clear in a
     * terminal, it goes to the top of the view.
     */
    backToPrompt() {
        if (this.selection.selected) this.selection.unselect(false);
        this.focusInput();
        this.scroller.clear();
    }

    /**
     * Ctrl-C. Off a Mac, with text selected, it copies, as usual there.
     * Otherwise it interrupts the running command, or closes a finished
     * one's pager, or copies the selected command and its output.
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
        if (!c) return false;
        this.copy(c);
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

    /**
     * Enter in the prompt: run a command, or send a line to the running one.
     * @param {string} text
     */
    submit(text) {
        if (this.session.input(text + "\n")) return;
        if (!this.session.run(text)) return;
        this.selection.selected = null;
        this.scroller.toEnd();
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
        if (c.pager?.state === "open" && scroller.following) scroller.anchor = c;
        scroller.following = false;
        // The first time it waits to be read, it's what to read: it takes
        // the keyboard, unless the user is typing.
        const read = c.pager?.state === "paused" && from === "open" && !this.selection.selected
            && this.prompt.hasFocus && this.prompt.state.doc.length === 0;
        this.updateComplete.then(() => {
            if (read) this.selection.select(c);
            scroller.follow();
            scroller.readAhead();
        });
    }

    /**
     * A click in the empty space below the prompt focuses it, unless it ends
     * a text selection.
     * @param {MouseEvent} e
     */
    clickCells(e) {
        if (this.clickLink(e)) return;
        if (!(/** @type {HTMLElement} */ (e.target)).matches(".cells, .spacer") || !getSelection()?.isCollapsed) return;
        this.focusInput();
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
        this.session.send({type: "open", uri: a.href});
        const name = decodeURIComponent(a.pathname.split("/").filter(Boolean).at(-1) ?? a.pathname);
        this.note(`Opening ${name}…`);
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

    willUpdate() {
        const dir = this.session.dir;
        if (dir) document.title = `${dir.split("/").at(-1) || "/"} - Console`;
    }

    updated() {
        const session = this.session;
        // Tick the running command's duration.
        if (session.running && !this.ticker) {
            this.ticker = setInterval(() => this.requestUpdate(), 1000);
        } else if (!session.running && this.ticker) {
            clearInterval(this.ticker);
            this.ticker = 0;
        }
        // The input follows the mode: the password field while there is one,
        // and the prompt when it goes, or when a program starts or stops
        // reading. But not away from a selected command or the find bar.
        const modeChanged = session.mode !== this.lastMode;
        this.lastMode = session.mode;
        const lost = this.hadSecret && !session.secret;
        this.hadSecret = session.secret;
        if (session.secret) {
            /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"))?.focus();
        } else if (lost || modeChanged && !this.prompt.hasFocus && !this.selection.selected && !this.finder.open) {
            this.prompt.focus();
        }
    }

    render() {
        const session = this.session;
        return html`
            ${this.finder.render()}
            <div class="cells" @click=${this.clickCells} @auxclick=${this.clickLink}>
                <div class="commands" role="tree" aria-label="Commands"
                    @keydown=${(/** @type {KeyboardEvent} */ e) => this.selection.key(e)}
                    @focusout=${(/** @type {FocusEvent} */ e) => this.selection.blur(e)}>
                    ${session.commands.map((c) => this.renderCommand(c))}
                </div>
                ${this.renderPrompt()}
                <div class="spacer" aria-hidden="true"></div>
                <span class="measure" aria-hidden="true">0000000000</span>
            </div>
            <div class="status">
                <span role="status">${this.notice ? html`<span class="notice">${this.notice}</span>` : nothing}${
                    session.shellName || "…"}${this.renderJob()}${session.running && !session.mode.canonical
                    ? html` · <span title="This program reads keys directly; it may need a terminal, which isn't supported yet.">raw input</span>`
                    : nothing}</span>
                <span>${session.connected ? `Connected · ${session.dir}` : "Disconnected"}</span>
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
        return html`<div class="command ${c.done || !c.slow ? "" : "running"} ${selected ? "selected" : ""}" data-id=${c.id}
                role="treeitem" aria-selected=${selected ? "true" : "false"} tabindex=${selected ? "-1" : nothing}
                aria-expanded=${hasOutput ? String(!c.output.collapsed) : nothing} aria-label=${c.input}>
            <div class="cell input" @dblclick=${(/** @type {MouseEvent} */ e) => this.toggleOutput(e, c)}>
                <span class="gutter">›</span>
                <div class="body">${inputView}</div>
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
                    this.session.stop();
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

    /** @param {Command} c */
    renderPagerNote(c) {
        const state = c.pager?.state;
        let note = "";
        if (state === "paused" || state === "reading") note = "More below…";
        else if (state === "closed") note = `Stopped reading after ${c.pager?.lines.toLocaleString()} lines`;
        else return nothing;
        return html`<div class="cell info"><span class="gutter"></span><div class="body">${note}</div></div>`;
    }

    /** What the status bar says is running: the foreground program, or the shell. */
    renderJob() {
        const job = this.session.running?.job;
        if (!job) return nothing;
        return job.pgid === 0
            ? html` · <span title="Bash is running a builtin, function or loop">running in bash</span>`
            : html` · <span title=${`Foreground process group ${job.pgid}`}>running ${job.name || `group ${job.pgid}`}</span>`;
    }

    renderPrompt() {
        const session = this.session;
        if (session.closed !== null) {
            return html`<div class="cell info"><span class="gutter"></span><div class="body">Shell exited${
                session.closed ? ` (${session.closed})` : ""}.</div></div>`;
        }
        // Input to a command, until it's run a while, looks like the prompt.
        const command = session.running;
        const running = Boolean(command && (command.slow || session.waiting));
        if (session.secret) {
            return html`
                <div class="cell current stdin prompting">
                    <span class="gutter">›</span>
                    <form class="body" @submit=${this.submitSecret}>
                        ${command?.output.promptEl}
                        <input class="secret-input" type="password" autocomplete="off" autofocus
                            aria-label="Hidden input for the running command">
                    </form>
                </div>`;
        }
        const dir = session.dir && (session.dir.split("/").at(-1) || "/");
        // A paged command is waiting on the reader: it says so, held in view
        // at the bottom, wherever the reading is.
        const paused = running && command ? paging(command) : false;
        const stuck = (!running || paused) && this.scroller.promptStuck;
        return html`
            <div class="cell current ${running ? "stdin" : "idle"} ${paused ? "paused" : ""} ${session.prompting ? "prompting" : ""} ${stuck ? "stuck" : ""}"
                title=${running ? "Input to the running command. Ctrl-C interrupts, Ctrl-D sends EOF." : ""}>
                <span class="gutter">${paused ? "⏸" : running ? "›" : html`<span class="dir" title=${session.dir}>${dir}</span> ›`}</span>
                <div class="body">${paused
                    ? html`<span class="paused-note">Paused · more output loads as you read</span>`
                    : command ? command.output.promptEl : nothing}${this.prompt.dom}</div>
            </div>`;
    }
}

customElements.define("rag-console", ConsoleElement);
