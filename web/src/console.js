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
    }
}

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
        this.conn = new Connection();
        this.prompt = createPrompt({
            onSubmit: (text) => this.submit(text),
            onInterrupt: () => {
                if (!this.running) return false;
                this.conn.send({type: "interrupt"});
                return true;
            },
            onEOF: () => {
                if (!this.running) return false;
                this.conn.send({type: "input", data: "\x04"});
                return true;
            },
        });
        this.resizeObserver = new ResizeObserver(() => this.sendSize());
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    /** The command that hasn't finished yet, if any. */
    get running() {
        return this.commands.find((c) => !c.done);
    }

    /** Password prompts get a masked field instead of the editor. */
    get secret() {
        return Boolean(this.running) && !this.mode.echo && this.mode.canonical;
    }

    /** @param {boolean} isShell */
    newOutput(isShell) {
        return new OutputView({isShell, rows: this.lastRows || 24, onRender: () => this.follow()});
    }

    /** Scrolls to the bottom if the user hasn't scrolled up. */
    follow() {
        const cells = this.querySelector(".cells");
        if (cells && this.following) cells.scrollTop = cells.scrollHeight;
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
            this.following = cells.scrollHeight - cells.scrollTop - cells.clientHeight < 4;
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
        const id = this.nextId++;
        this.commands.push(new Command(id, text, this.newOutput(false)));
        this.following = true;
        this.requestUpdate();
        this.conn.send({type: "run", id, command: text});
    }

    stop() {
        const c = this.running;
        if (!c) return;
        c.stopping = true;
        this.conn.send({type: "stop"});
        this.requestUpdate();
        this.prompt.focus();
    }

    renderStop() {
        const stopping = Boolean(this.running?.stopping);
        return html`<button class="stop" @click=${() => this.stop()} ?disabled=${stopping}
            title="Signal the running program to end: SIGINT, then SIGTERM, then SIGKILL, until it does. Ctrl-C only sends ^C, which programs may ignore."
            >${stopping ? "Stopping…" : "Stop"}</button>`;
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
        c.job = null;
        c.output.flush();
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

    /** @param {Command} c */
    renderCommand(c) {
        return html`
            ${c.inputView
                ? html`<div class="cell input"><span class="gutter">›</span><div class="body">${c.inputView}</div></div>`
                : nothing}
            ${c.output.el}
            ${c.done && c.exitCode !== undefined && c.exitCode !== 0
                ? html`<div class="cell info"><span class="gutter"></span><div class="body">${
                    c.exitCode === 130 ? "interrupted" : `exit ${c.exitCode}`}</div></div>`
                : nothing}`;
    }

    renderPrompt() {
        if (this.closed !== null) {
            return html`<div class="cell info"><span class="gutter"></span><div class="body">Shell exited${
                this.closed ? ` (${this.closed})` : ""}.</div></div>`;
        }
        const running = Boolean(this.running);
        if (this.secret) {
            return html`
                <div class="cell current stdin">
                    <span class="gutter">⚿</span>
                    <form class="body" @submit=${this.submitSecret}>
                        ${this.running?.output.promptEl}
                        <input class="secret-input" type="password" autocomplete="off" autofocus
                            aria-label="Hidden input for the running command">
                    </form>
                    ${this.renderStop()}
                </div>`;
        }
        return html`
            <div class="cell current ${running ? "stdin" : ""}"
                title=${running ? "Input to the running command. Ctrl-C interrupts, Ctrl-D sends EOF." : ""}>
                <span class="gutter">${running ? "⌨" : "›"}</span>
                <div class="body">${this.running?.output.promptEl}${this.prompt.dom}</div>
                ${running ? this.renderStop() : nothing}
            </div>`;
    }

    render() {
        return html`
            <div class="cells">
                ${this.commands.map((c) => this.renderCommand(c))}
                ${this.renderPrompt()}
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
        for (const c of this.commands) c.output.setInlinePrompt(c === running && this.mode.canonical);
        this.follow();
        if (this.secret) {
            /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"))?.focus();
        } else if (changed.has("mode") && !this.prompt.hasFocus) {
            this.prompt.focus();
        }
    }
}

customElements.define("rag-console", ConsoleElement);
