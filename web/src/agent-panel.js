/**
 * <rag-agent>: a conversation with a coding agent (agent.js), beside the
 * shell it's about. Its reply can have commands for the shell in it, which go
 * to the prompt, for the user to run or not.
 */
import {LitElement, html, nothing} from "lit";
import {Agent, details} from "./agent.js";
import {ring} from "./icons.js";
import {markdown} from "./markdown.js";

/** @typedef {import("./agent.js").About} About */
/** @typedef {import("./agent.js").Entry} Entry */

/** What code for a shell is said to be in. */
const SHELL = /^(sh|bash|zsh|fish|shell)$/;
/** What's asked about a command, if nothing is. */
const EXPLAIN = "Explain this";

export class AgentElement extends LitElement {
    heading = "Agent";

    /**
     * @param {() => Agent} start starts one, in the shell's folder
     * @param {(command: string) => void} toPrompt puts a command in the shell's prompt
     */
    constructor(start, toPrompt) {
        super();
        this.start = start;
        this.toPrompt = toPrompt;
        /** @type {About | null} the command the next question is about */
        this.about = null;
        /** @type {{text: string, about: About | null} | null} what's asked as soon as it can be */
        this.next = null;
        /** Whether the end of the conversation stays in view. */
        this.follows = true;
        this.agent = this.begin();
    }

    createRenderRoot() {
        return this;
    }

    begin() {
        const agent = this.start();
        agent.addEventListener("change", () => this.requestUpdate());
        agent.addEventListener("ready", () => {
            const {next} = this;
            this.next = null;
            if (next && agent === this.agent) agent.ask(next.text, next.about);
        });
        return agent;
    }

    /** Ends the conversation, and starts another. */
    restart() {
        this.agent.end();
        this.agent = this.begin();
        this.requestUpdate();
        this.focus();
    }

    dispose() {
        this.agent.end();
    }

    get input() {
        return /** @type {HTMLTextAreaElement | null} */ (this.querySelector("textarea"));
    }

    focus() {
        this.input?.focus();
    }

    /** The next question is about a command. @param {About} about */
    ask(about) {
        this.about = about;
        this.requestUpdate();
    }

    submit() {
        const {input, about, agent} = this;
        const text = input?.value.trim() || (about ? EXPLAIN : "");
        if (!input || !text || this.next || agent.state === "working" || agent.state === "ended") return;
        input.value = "";
        this.about = null;
        this.follows = true;
        if (agent.state === "starting") this.next = {text, about};
        else agent.ask(text, about);
        this.requestUpdate();
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.isComposing) return;
        if (e.key === "Enter" && !e.shiftKey) {
            e.preventDefault();
            this.submit();
        } else if (e.key === "Escape" && this.agent.state === "working") {
            e.preventDefault(); // which would close it
            this.agent.cancel();
        }
    }

    updated() {
        const log = this.querySelector(".log");
        if (log && this.follows) log.scrollTop = log.scrollHeight;
    }

    /** @param {string} text @param {string} language */
    code(text, language) {
        return html`<div class="code"><pre>${text}</pre><div class="does">
            ${SHELL.test(language) ? html`<button type="button" title="Put it in the prompt, to run or not" @click=${() => this.toPrompt(text)}>To prompt</button>` : nothing}
            <button type="button" @click=${() => navigator.clipboard.writeText(text)}>Copy</button>
        </div></div>`;
    }

    /** @param {About | null} about */
    subject(about) {
        return about ? html`<code class="subject" title=${about.input}>${about.input}</code>` : nothing;
    }

    /** @param {Entry} e */
    entry(e) {
        switch (e.is) {
            case "asked": return html`<div class="asked">${this.subject(e.about)}<div>${e.text}</div></div>`;
            case "said": return html`<div class="said">${markdown(e.text, (code, language) => this.code(code, language))}</div>`;
            case "note": return html`<p class="note">${e.text}</p>`;
            case "did": {
                const {title = "", status} = e.call;
                if (!e.options) return html`<div class="did ${status ?? ""}" title=${title}>${title}${status === "failed" ? " (failed)" : ""}</div>`;
                const more = details(e.call);
                return html`<div class="wants" role="group" aria-label="The agent asks to">
                    <div class="what">${title}</div>${more && more !== title ? html`<pre>${more}</pre>` : nothing}
                    <div class="does">${e.options.map((o) => html`<button type="button" @click=${() => e.answer?.(o.optionId)}>${o.name}</button>`)}</div>
                </div>`;
            }
        }
    }

    render() {
        const {agent, about, next} = this;
        const {state, modes} = agent;
        const asks = agent.entries.some((e) => e.is === "did" && e.options);
        return html`
            <div class="log" tabindex="0" role="log" aria-label="Conversation" @scroll=${(/** @type {Event} */ e) => {
                const log = /** @type {HTMLElement} */ (e.currentTarget);
                this.follows = log.scrollHeight - log.scrollTop - log.clientHeight < 8;
            }}>
                ${agent.entries.map((e) => this.entry(e))}
                ${next ? this.entry({is: "asked", ...next}) : nothing}
                ${state === "working" && !asks || next ? html`<div class="busy">${ring}${next ? "Starting…" : "Working…"}</div>` : nothing}
                ${state === "ended" ? html`<div class="does"><button type="button" @click=${this.restart}>Try again</button></div>` : nothing}
            </div>
            <form @submit=${(/** @type {Event} */ e) => {
                e.preventDefault();
                this.submit();
            }}>
                ${about ? html`<div class="chosen">${this.subject(about)}<button type="button" aria-label="Don’t ask about this command" title="Don’t ask about this command" @click=${() => {
                    this.about = null;
                    this.requestUpdate();
                    this.focus();
                }}>×</button></div>` : nothing}
                <textarea rows="2" aria-label="Ask the agent" placeholder=${about ? EXPLAIN : `Ask ${agent.name === "Agent" ? "the agent" : agent.name}`} @keydown=${this.key}></textarea>
                <div class="does">
                    ${modes?.availableModes.length ? html`<select aria-label="Mode" title=${modes.availableModes.find((m) => m.id === modes.currentModeId)?.description ?? "Mode"}
                        @change=${(/** @type {Event} */ e) => agent.setMode(/** @type {HTMLSelectElement} */ (e.target).value)}>
                        ${modes.availableModes.map((m) => html`<option value=${m.id} ?selected=${m.id === modes.currentModeId}>${m.name}</option>`)}</select>` : nothing}
                    <span></span>
                    ${agent.entries.length && state === "ready" ? html`<button type="button" title="Start another conversation" @click=${this.restart}>New</button>` : nothing}
                    ${state === "working" ? html`<button type="button" title="Stop (Esc)" @click=${() => agent.cancel()}>Stop</button>`
                        : html`<button class="ask" ?disabled=${state === "ended" || Boolean(next)}>Ask</button>`}
                </div>
            </form>`;
    }
}

customElements.define("rag-agent", AgentElement);
