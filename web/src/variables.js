/**
 * <rag-variables>: the shell's variables: those set in it since it started,
 * and its environment. They're as they were after the last command, and
 * those it changed are marked.
 */
import {LitElement, html, nothing} from "lit";

/** @typedef {import("./protocol").Variable} Variable */

export class VariablesElement extends LitElement {
    heading = "Variables";

    /** @param {import("./session.js").Session<any>} session */
    constructor(session) {
        super();
        this.session = session;
        /** @type {Variable[] | null} null until it has said */
        this.variables = null;
        /** Whether they've been listed before, so that there are values in was to compare with. */
        this.fresh = false;
        /** @type {Map<string, string>} the values before the last command */
        this.was = new Map();
        this.filter = "";
        /** @type {Set<string>} those shown in full */
        this.open = new Set();
        /** The last command, folder and session when they were last asked for, to ask once for each. */
        this.askedAt = "";
        session.on("variables", (variables) => {
            this.was = new Map(this.variables?.map((v) => [v.name, v.value]));
            this.fresh = this.variables !== null;
            this.variables = variables;
            this.requestUpdate();
        });
        session.on("change", () => this.ask());
        this.ask();
    }

    createRenderRoot() {
        return this;
    }

    /** Asks for them, if a command has run or the folder changed since. */
    ask() {
        const {session} = this;
        if (this.askedAt && !this.isConnected || !session.connected || session.running || session.ended) return;
        const now = [session.commandList.at(-1)?.id, session.dir, session.id].join(" ");
        if (now === this.askedAt) return;
        this.askedAt = now;
        session.askVariables();
    }

    focus() {
        /** @type {HTMLElement | null} */ (this.querySelector("input"))?.focus();
    }

    /** @param {string} name */
    toggle(name) {
        if (!getSelection()?.isCollapsed) return; // it was to select text
        if (!this.open.delete(name)) this.open.add(name);
        this.requestUpdate();
    }

    /** @param {string} title @param {Variable[]} variables */
    group(title, variables) {
        if (!variables.length) return nothing;
        return html`<h3>${title}</h3><dl>${variables.map((v) => {
            const changed = this.fresh && this.was.get(v.name) !== v.value;
            const open = this.open.has(v.name);
            return html`<div class="variable ${changed ? "changed" : ""} ${open ? "open" : ""}" @click=${() => this.toggle(v.name)}>
                <dt title=${v.name}>${v.name}</dt><dd>${v.value}</dd></div>`;
        })}</dl>`;
    }

    render() {
        const words = this.filter.toLowerCase().split(/\s+/);
        const shown = (this.variables ?? []).filter((v) => {
            const text = `${v.name}=${v.value}`.toLowerCase();
            return words.every((w) => text.includes(w));
        });
        return html`
            <input type="search" placeholder="Filter" aria-label="Filter variables" spellcheck="false" autocomplete="off"
                @input=${(/** @type {InputEvent} */ e) => {
                    this.filter = /** @type {HTMLInputElement} */ (e.target).value;
                    this.requestUpdate();
                }}>
            <div class="list" tabindex="0" role="group" aria-label="Variables">
                ${this.group("Set in this shell", shown.filter((v) => !v.exported))}
                ${this.group("Environment", shown.filter((v) => v.exported))}
                ${shown.length ? nothing : html`<p>${this.variables ? "Nothing matches" : this.session.running ? "Once the command ends…" : ""}</p>`}
            </div>`;
    }
}

customElements.define("rag-variables", VariablesElement);
