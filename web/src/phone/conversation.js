/**
 * <rag-conversation>: a conversation with a coding agent on a phone: the page
 * that a tab has for it (agent/view.js), under what it's called. The phone is one
 * more client of the agent's session, which goes on when it goes.
 */
import {LitElement, html} from "lit";
import {Agent} from "../agent/agent.js";
import {AgentElement} from "../agent/view.js";
import {readFile} from "../app/app.js";
import {FileElement} from "../console/file-panel.js";
import {baseName, shortDir} from "../console/session.js";
import {PhoneConnection} from "./connection.js";

/** An agent's connection, which the agent isn't told the end of. */
class AgentConnection extends PhoneConnection {
    leave() {
        this.close();
    }
}

/** An agent in a session that's there: with it gone, looking for it doesn't start another. */
class PhoneAgent extends Agent {
    /** @param {any} message */
    receive(message) {
        if (message.type === "gone" && !this.there) this.dispatchEvent(new Event("left"));
        else super.receive(message);
    }
}

export class ConversationElement extends LitElement {
    /**
     * @param {string} session
     * @param {string} conversation the agent's
     * @param {Pick<import("./session.js").SessionElement["on"], "back" | "lost" | "note">} on
     */
    constructor(session, conversation, on) {
        super();
        this.on = on;
        this.id = `session-${session}`;
        this.agent = new PhoneAgent((agent) => {
            const conn = new AgentConnection(() => ({session: agent.session, dir: agent.dir, agent: conversation}));
            conn.addEventListener("close", () => agent.ended || on.lost());
            return conn;
        }, "", conversation, session);
        this.agent.addEventListener("left", () => {
            on.note("The agent has ended");
            on.back();
        });
        this.agent.addEventListener("change", () => this.requestUpdate());
        this.view = new AgentElement(this.agent, {
            note: on.note,
            beside: (content) => this.show(content),
            openURL: (url) => void window.open(url, "_blank", "noopener"),
            open: (past) => this.agent.open(past),
            settings: ["model", "thought_level", "mode"],
            shell: () => null,
        });
        this.view.touch = true;
        this.view.addEventListener("click", (e) => {
            const link = /** @type {Element} */ (e.target).closest("a.file");
            if (!(link instanceof HTMLAnchorElement)) return;
            e.preventDefault();
            this.show(new FileElement(link.href, readFile(undefined, link.href)));
        });
        // The connection may be dead, and the browser not know. It's told of only what it hasn't heard.
        this.woke = () => document.visibilityState === "visible" && this.agent.live && this.agent.conn?.again();
        document.addEventListener("visibilitychange", this.woke);
        this.agent.connect();
    }

    createRenderRoot() {
        return this;
    }

    /** Leaves it to go on. */
    leave() {
        document.removeEventListener("visibilitychange", this.woke);
        this.view.dispose();
        this.remove();
    }

    /** Shows what a tab would beside it, over it. @param {import("../app/panel.js").Content} content */
    show(content) {
        const dialog = document.createElement("dialog");
        dialog.className = "over";
        const close = Object.assign(document.createElement("button"), {className: "back", ariaLabel: "Back", onclick: () => dialog.close()});
        const header = document.createElement("header");
        header.append(close, Object.assign(document.createElement("div"), {className: "title", textContent: content.heading}));
        dialog.append(header, content);
        dialog.addEventListener("close", () => dialog.remove());
        this.append(dialog);
        dialog.showModal();
    }

    render() {
        const {agent, view} = this;
        return html`
            <header>
                <button class="back" aria-label="Sessions" @click=${this.on.back}></button>
                <div class="titles">
                    <div class="title">${agent.called}</div>
                    <div class="detail" role="status">${agent.live || agent.ended ? [agent.name, baseName(shortDir(agent.dir, agent.home))].filter(Boolean).join(" · ") : agent.away ? "Reconnecting…" : "Connecting…"}</div>
                </div>
            </header>
            ${view}`;
    }
}

customElements.define("rag-conversation", ConversationElement);
