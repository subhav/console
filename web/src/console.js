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

/** The least room kept below the prompt, as a fraction of the view's height. */
const RESERVE = 0.25;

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
        /** @type {string | null} a command to run once the paged one quits */
        this.queued = null;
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
            onInterrupt: () => {
                // Like q in less. Its program may have finished already,
                // leaving the rest in the pipe.
                const paged = this.commands.find(paging);
                if (paged) {
                    this.conn.send({type: "pager", id: paged.id, action: "close"});
                    return true;
                }
                if (!this.running) return false;
                this.conn.send({type: "interrupt"});
                return true;
            },
            onEOF: () => {
                if (!this.running || this.paged) return false;
                this.conn.send({type: "input", data: "\x04"});
                return true;
            },
            onStop: () => {
                const c = this.running;
                if (!c) return false;
                this.stop(c);
                return true;
            },
            onClear: () => this.clear(),
            onNavigate: (by) => this.navigate(by),
            // While a command runs, the prompt is its input: no shell history,
            // and completion only from a program reading keys, which the
            // server completes in if it's waiting in readline.
            history: () => (this.running && !this.paged ? [] : this.history),
            complete: (before) => {
                if (!this.connected || this.paged || (this.running && this.mode.canonical)) return Promise.resolve(null);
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
     * The running command, if it's waiting on its pager: the prompt is the
     * shell's then, and running a command quits the pager first.
     */
    get paged() {
        const c = this.running;
        return c && paging(c) ? c : null;
    }

    /** Password prompts get a masked field instead of the editor. */
    get secret() {
        return Boolean(this.running) && !this.paged && !this.mode.echo && this.mode.canonical;
    }

    /** @param {boolean} isShell */
    newOutput(isShell) {
        return new OutputView({isShell, rows: this.lastRows || 24, onRender: () => this.follow()});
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
     * Ctrl-Up and Ctrl-Down: selects the command before or after the
     * selected one (from the prompt, the last command) and scrolls it to the
     * top. Past the last command, back to the prompt.
     * @param {number} by -1 or 1
     */
    navigate(by) {
        const commands = this.commands.filter((c) => c.inputView);
        const i = this.selected ? commands.indexOf(this.selected) : commands.length;
        const next = Math.max(0, i + by);
        this.selected = commands[next] ?? null;
        this.anchor = null;
        this.requestUpdate();
        const cells = /** @type {HTMLElement} */ (this.querySelector(".cells"));
        if (!this.selected) {
            this.following = true;
            this.follow();
            return;
        }
        this.updateComplete.then(() => {
            const el = this.selected && this.commandEl(this.selected);
            if (!el) return;
            cells.scrollTop = el.offsetTop;
            this.following = false;
        });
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
    }

    /**
     * A click in the empty space below the prompt focuses it, unless it ends
     * a text selection.
     * @param {MouseEvent} e
     */
    clickCells(e) {
        const target = /** @type {HTMLElement} */ (e.target);
        if (!target.matches(".cells, .spacer") || !window.getSelection()?.isCollapsed) return;
        const secret = /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"));
        if (secret) secret.focus();
        else this.prompt.focus();
    }

    connectedCallback() {
        super.connectedCallback();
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
            if (Math.abs(cells.scrollTop - this.scrolledTo) > 1) this.anchor = null;
            // Paged output isn't followed: it would read on without end.
            this.following = !this.commands.some(paging)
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
        const paged = this.paged;
        if (paged) {
            // Quit the pager, which ends its program, then run this.
            if (text.trim() === "") return;
            this.queued = text;
            this.conn.send({type: "pager", id: paged.id, action: "close"});
            return;
        }
        if (this.running) {
            this.conn.send({type: "input", data: text + "\n"});
            return;
        }
        if (text.trim() === "") return;
        const id = this.nextId++;
        if (this.history.at(-1) !== text) this.history.push(text);
        this.commands.push(new Command(id, text, this.newOutput(false)));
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
        this.prompt.focus();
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
                <button class="icon stop" @click=${() => this.stop(c)} ?disabled=${c.stopping}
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
            <button class="icon" title="Copy command" aria-label="Copy command"
                @click=${() => navigator.clipboard.writeText(c.input)}>${copyIcon}</button>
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

    /** Ctrl-C, Ctrl-\ and Ctrl-L in the password field, as in the editor. @param {KeyboardEvent} e */
    secretKey(e) {
        if (!e.ctrlKey || e.altKey || e.metaKey) return;
        const c = this.running;
        if (!c) return;
        if (e.key === "l") {
            this.clear();
        } else if (e.key === "c") {
            this.conn.send({type: "interrupt"});
        } else if (e.key === "\\") {
            this.stop(c);
        } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
            this.navigate(e.key === "ArrowUp" ? -1 : 1);
        } else {
            return;
        }
        e.preventDefault();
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
                }
                return;
            case "exit":
                this.finish(u.id, u.code);
                this.setDir(u.dir);
                return;
            case "pager": {
                const c = this.find(u.id);
                if (!c) return;
                // Keep the command at the top of the view while it pages,
                // unless the user had scrolled away.
                if (u.state === "open" && this.following) this.anchor = c;
                c.pager = {state: u.state, lines: u.lines};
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
        this.requestUpdate();
        if (this.queued !== null && !this.running) {
            const text = this.queued;
            this.queued = null;
            this.submit(text);
        }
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
    }

    /** @param {Command} c */
    renderCommand(c) {
        if (!c.inputView) return c.output.el; // the shell's own output
        return html`<div class="command ${c.done ? "" : "running"} ${c === this.selected ? "selected" : ""}" data-id=${c.id}>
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
        // While a command waits on its pager, the prompt is the shell's, and
        // stays in view at the bottom.
        const running = Boolean(this.running) && !this.paged;
        const pinned = this.commands.some(paging);
        if (this.secret) {
            return html`
                <div class="cell current stdin">
                    <span class="gutter">⚿</span>
                    <form class="body" @submit=${this.submitSecret}>
                        ${this.running?.output.promptEl}
                        <input class="secret-input" type="password" autocomplete="off" autofocus
                            @keydown=${this.secretKey}
                            aria-label="Hidden input for the running command">
                    </form>
                </div>`;
        }
        const dir = this.dir && (this.dir.split("/").at(-1) || "/");
        return html`
            <div class="cell current ${running ? "stdin" : "idle"} ${pinned ? "pinned" : ""}"
                title=${running ? "Input to the running command. Ctrl-C interrupts, Ctrl-D sends EOF." : ""}>
                <span class="gutter">${running ? "⌨" : html`<span class="dir" title=${this.dir}>${dir}</span> ›`}</span>
                <div class="body">${running ? this.running?.output.promptEl : nothing}${this.prompt.dom}</div>
            </div>`;
    }

    render() {
        return html`
            <div class="cells" @click=${this.clickCells}>
                ${this.commands.map((c) => this.renderCommand(c))}
                ${this.renderPrompt()}
                <div class="spacer" aria-hidden="true"></div>
                <span class="measure" aria-hidden="true">0000000000</span>
            </div>
            <div class="status">
                <span>${this.shellName || "…"}${this.renderJob()}${this.running && !this.mode.canonical
                    ? html` · <span title="This program reads keys directly; it may need a terminal, which isn't supported yet.">raw input</span>`
                    : nothing}</span>
                <span>${this.connected ? `Connected · ${this.dir}` : "Disconnected"}</span>
            </div>`;
    }

    /** @param {import("lit").PropertyValues} changed */
    updated(changed) {
        // While a command reads lines, its prompt ("Name: ") goes in front of
        // the input. Programs in raw mode echo typing themselves.
        const running = this.running;
        for (const c of this.commands) c.output.setInlinePrompt(c === running && !this.paged && this.mode.canonical);
        // Tick the running command's duration.
        if (running && !this.ticker) {
            this.ticker = setInterval(() => this.requestUpdate(), 1000);
        } else if (!running && this.ticker) {
            clearInterval(this.ticker);
            this.ticker = 0;
        }
        this.follow();
        if (this.secret) {
            /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"))?.focus();
        } else if (changed.has("mode") && !this.prompt.hasFocus) {
            this.prompt.focus();
        }
    }
}

customElements.define("rag-console", ConsoleElement);
