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

export class ConsoleElement extends LitElement {
    // No decorators: reactive properties are declared statically, and fields
    // are assigned in the constructor. (A native class field would shadow
    // Lit's accessor and silently break re-rendering.)
    static properties = {
        commands: {state: true},
        connected: {state: true},
        dir: {state: true},
        shellName: {state: true},
    };

    constructor() {
        super();
        /** @type {Command[]} */
        this.commands = [];
        this.connected = false;
        this.dir = "";
        this.shellName = "";

        /** @type {Map<number, HTMLElement>} cached highlighted inputs */
        this.inputViews = new Map();
        this.nextId = 1;
        this.conn = new Connection();
        this.prompt = createPrompt({onSubmit: (cmd) => this.run(cmd)});
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    connectedCallback() {
        super.connectedCallback();
        this.conn.addEventListener("open", () => { this.connected = true; });
        this.conn.addEventListener("close", () => { this.connected = false; });
        this.conn.addEventListener("update", (e) => {
            this.apply(/** @type {CustomEvent<Update>} */ (e).detail);
        });
        this.conn.connect();
    }

    firstUpdated() {
        this.prompt.focus();
    }

    /** @param {string} input */
    run(input) {
        const id = this.nextId++;
        this.commands = [...this.commands, {id, input, chunks: [], state: "pending"}];
        this.conn.send({type: "run", id, command: input});
    }

    /** @param {Update} u */
    apply(u) {
        switch (u.type) {
            case "hello":
                this.shellName = u.shell;
                this.dir = u.dir;
                document.title = `${u.dir} - Console`;
                return;
            case "started":
                this.update1(u.id, (c) => ({...c, state: "running"}));
                return;
            case "output":
                this.update1(u.id, (c) => ({
                    ...c, chunks: appendChunk(c.chunks, u.stream, u.data),
                }));
                return;
            case "exit":
                this.update1(u.id, (c) => ({...c, state: "done", exitCode: u.code}));
                this.dir = u.dir;
                document.title = `${u.dir} - Console`;
                return;
            case "error":
                console.error("server error", u);
                return;
            default:
                // Exhaustiveness check: tsc errors here if a case is missing.
                /** @type {never} */ const unreachable = u;
                return unreachable;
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
        let input = this.inputViews.get(c.id);
        if (!input) {
            input = highlighted(c.input);
            this.inputViews.set(c.id, input);
        }
        return html`
            <div class="cell input"><span class="gutter">›</span><div class="body">${input}</div></div>
            ${c.chunks.map((ch) => html`
                <div class="cell ${ch.stream}">
                    <span class="gutter">${ch.stream === "stderr" ? "⨯" : "‹"}</span>
                    <div class="body">${ch.data}</div>
                </div>`)}
            ${c.state === "done" && c.exitCode !== 0
                ? html`<div class="cell info"><span class="gutter"></span><div class="body">exit ${c.exitCode}</div></div>`
                : nothing}`;
    }

    render() {
        return html`
            <div class="cells">
                ${this.commands.map((c) => this.renderCommand(c))}
                <div class="cell current"><span class="gutter">›</span><div class="body">${this.prompt.dom}</div></div>
            </div>
            <div class="status">
                <span>${this.shellName || "…"}</span>
                <span>${this.connected ? `Connected · ${this.dir}` : "Disconnected"}</span>
            </div>`;
    }

    /** @param {import("lit").PropertyValues} changed */
    updated(changed) {
        if (changed.has("commands")) {
            this.prompt.dom.scrollIntoView({block: "nearest"});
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
