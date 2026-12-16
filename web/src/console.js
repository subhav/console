/**
 * <rag-console>: the list of command cells plus the prompt.
 *
 * @typedef {import("./protocol").Command} Command
 * @typedef {import("./protocol").Update} Update
 * @typedef {import("./protocol").Stream} Stream
 */
import {LitElement, html, nothing} from "lit";
import {Connection} from "./connection.js";
import {createPrompt, highlighted} from "./editor.js";
import {renderANSI, styleToCSS} from "./ansi.js";

/** @typedef {Command["chunks"][number]} Chunk */

/** Parsed output, cached per chunk object (chunks are replaced, not mutated). */
const rendered = new WeakMap();

/** @param {Chunk} chunk */
function renderChunk(chunk) {
    let out = rendered.get(chunk);
    if (!out) {
        const lines = renderANSI(chunk.data);
        // A trailing newline leaves an empty last line; don't draw it.
        if (lines.length > 1 && lines.at(-1)?.length === 0) lines.pop();
        out = lines.map((line, i) => html`${i ? "\n" : ""}${line.map((span) => {
            const css = styleToCSS(span.style);
            return css ? html`<span style=${css}>${span.text}</span>` : span.text;
        })}`);
        rendered.set(chunk, out);
    }
    return out;
}

export class ConsoleElement extends LitElement {
    // No decorators: reactive properties are declared statically, and fields
    // are assigned in the constructor. (A native class field would shadow
    // Lit's accessor and silently break re-rendering.)
    static properties = {
        commands: {state: true},
        connected: {state: true},
        closed: {state: true},
        dir: {state: true},
        shellName: {state: true},
        mode: {state: true},
    };

    constructor() {
        super();
        /** @type {Command[]} */
        this.commands = [];
        this.connected = false;
        /** @type {number | null} exit code once the shell has exited */
        this.closed = null;
        this.dir = "";
        this.shellName = "";
        this.mode = {echo: true, canonical: true};

        /** @type {Map<number, HTMLElement>} cached highlighted inputs */
        this.inputViews = new Map();
        this.nextId = 1;
        this.lastCols = 0;
        this.lastRows = 0;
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
        return this.commands.find((c) => c.id !== 0 && c.state === "pending");
    }

    /** Password prompts get a masked field instead of the editor. */
    get secret() {
        return Boolean(this.running) && !this.mode.echo && this.mode.canonical;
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
        this.resizeObserver.observe(/** @type {Element} */ (this.querySelector(".cells")));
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
        this.commands = [...this.commands, {id, input: text, chunks: [], state: "pending"}];
        this.conn.send({type: "run", id, command: text});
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
                    this.appendShellOutput(u.stream, u.data);
                } else {
                    this.update1(u.id, (c) => ({...c, chunks: appendChunk(c.chunks, u.stream, u.data)}));
                }
                return;
            case "exit":
                this.update1(u.id, (c) => ({...c, state: "done", exitCode: u.code}));
                this.setDir(u.dir);
                return;
            case "mode":
                this.mode = {echo: u.echo, canonical: u.canonical};
                return;
            case "closed":
                this.closed = u.code;
                this.commands = this.commands.map((c) => (c.state === "pending" ? {...c, state: "done"} : c));
                return;
            case "error":
                if (u.id !== undefined) {
                    this.update1(u.id, (c) => ({
                        ...c, state: "done", exitCode: -1,
                        chunks: appendChunk(c.chunks, "stderr", `console: ${u.message}\n`),
                    }));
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

    /** @param {string} dir */
    setDir(dir) {
        this.dir = dir;
        document.title = `${dir.split("/").at(-1) || "/"} - Console`;
    }

    /**
     * Output from the shell itself, between commands. Shown as its own block,
     * merged with the previous block if nothing ran in between.
     * @param {Stream} stream
     * @param {string} data
     */
    appendShellOutput(stream, data) {
        const last = this.commands.at(-1);
        if (last?.id === 0) {
            this.commands = [...this.commands.slice(0, -1), {...last, chunks: appendChunk(last.chunks, stream, data)}];
        } else {
            this.commands = [...this.commands, {id: 0, input: "", chunks: [{stream, data}], state: "done"}];
        }
    }

    /**
     * @param {number} id
     * @param {(c: Command) => Command} fn
     */
    update1(id, fn) {
        this.commands = this.commands.map((c) => (c.id === id ? fn(c) : c));
    }

    /** @param {Command} c */
    renderCommand(c) {
        /** @type {unknown} */
        let input = nothing;
        if (c.id !== 0) {
            let view = this.inputViews.get(c.id);
            if (!view) {
                view = highlighted(c.input);
                this.inputViews.set(c.id, view);
            }
            input = html`<div class="cell input"><span class="gutter">›</span><div class="body">${view}</div></div>`;
        }
        return html`
            ${input}
            ${c.chunks.map((ch) => html`
                <div class="cell ${ch.stream} ${c.id === 0 ? "shell" : ""}">
                    <span class="gutter">${ch.stream === "stderr" ? "⨯" : c.id === 0 ? "" : "‹"}</span>
                    <div class="body">${renderChunk(ch)}</div>
                </div>`)}
            ${c.state === "done" && c.exitCode !== undefined && c.exitCode !== 0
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
                        <input class="secret-input" type="password" autocomplete="off" autofocus
                            aria-label="Hidden input for the running command">
                    </form>
                </div>`;
        }
        return html`
            <div class="cell current ${running ? "stdin" : ""}"
                title=${running ? "Input to the running command. Ctrl-C interrupts, Ctrl-D sends EOF." : ""}>
                <span class="gutter">${running ? "⌨" : "›"}</span>
                <div class="body">${this.prompt.dom}</div>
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
                <span>${this.shellName || "…"}${this.running && !this.mode.canonical
                    ? html` · <span title="This program reads keys directly; it may need a terminal, which isn't supported yet.">raw input</span>`
                    : nothing}</span>
                <span>${this.connected ? `Connected · ${this.dir}` : "Disconnected"}</span>
            </div>`;
    }

    /** @param {import("lit").PropertyValues} changed */
    updated(changed) {
        if (changed.has("commands") || changed.has("mode")) {
            const cells = this.querySelector(".cells");
            if (cells) cells.scrollTop = cells.scrollHeight;
        }
        if (this.secret) {
            /** @type {HTMLInputElement | null} */ (this.querySelector(".secret-input"))?.focus();
        } else if (changed.has("mode") && !this.prompt.hasFocus) {
            this.prompt.focus();
        }
    }
}

/**
 * Appends output, merging with the previous chunk when it's the same stream,
 * so interleaved stdout/stderr stays in order.
 * @param {Command["chunks"]} chunks
 * @param {Stream} stream
 * @param {string} data
 * @returns {Command["chunks"]}
 */
function appendChunk(chunks, stream, data) {
    const last = chunks.at(-1);
    if (last && last.stream === stream) {
        return [...chunks.slice(0, -1), {stream, data: last.data + data}];
    }
    return [...chunks, {stream, data}];
}

customElements.define("rag-console", ConsoleElement);
