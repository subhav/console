/**
 * <rag-status>: the status bar. On the left, a button for other places to
 * be, which names the machine if it's another, and says how many sessions
 * there have no window; and the folder commands run in, or in its place,
 * briefly, a note like "Copied", or what's wrong (disconnected, the shell
 * didn't start). On the right, the modes that change what keys do, the
 * shell's state worth showing (its venv, say), and the shell.
 */
import {LitElement, html, nothing} from "lit";
import {MAC} from "./keys.js";

/** How long a note shows. */
const NOTICE_MS = 2000;

/** Version control's: a branch, forking. */
const vcsIcon = html`<svg class="icon" viewBox="0 0 16 16" width="12" height="12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.3"><circle cx="4.5" cy="3.5" r="1.6"/><circle cx="4.5" cy="12.5" r="1.6"/><circle cx="11.5" cy="5" r="1.6"/><path d="M4.5 5.1v5.8M11.5 6.6c0 3-7 2.5-7 4.3"/></svg>`;

/** A place to be: a machine, connected. */
const hostIcon = html`<svg class="icon" viewBox="0 0 16 16" width="12" height="12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="1.7" y="2.7" width="12.6" height="8.1" rx="1"/><path d="M5 13.8h6M8 10.8v3"/></svg>`;

export class StatusElement extends LitElement {
    /**
     * @param {import("./session.js").Session<any>} session
     * @param {() => string[]} modes the modes in effect, such as "Reads keys"
     */
    constructor(session, modes) {
        super();
        this.session = session;
        this.modes = modes;
        /** A note, like "Copied", until noticeTimer. */
        this.notice = "";
        this.noticeTimer = 0;
        /** How many sessions on this host have no window. */
        this.detached = 0;
        session.on("change", () => this.requestUpdate());
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    /**
     * Says something briefly: feedback for an action with nothing else to
     * show for it.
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

    render() {
        const s = this.session;
        const problem = s.problem || (s.shellName && !s.connected ? "Disconnected" : "");
        const left = this.notice
            ? html`<span class="notice">${this.notice}</span>`
            : problem
              ? html`<span class="problem" title=${problem}>${problem}</span>`
              : s.shellName ? html`<span title=${s.dir}>${s.short(s.dir)}</span>` : "…";
        const right = [
            ...this.modes().map((m) => html`${m}`),
            ...s.status.map((st) => html`<span title=${st.name}>${st.icon === "vcs" ? vcsIcon : nothing}${st.text}</span>`),
        ];
        if (s.shellName) right.push(html`<span class="shell">${s.shellName}</span>`);
        const host = [s.host, this.detached ? `${this.detached} detached` : ""].filter(Boolean).join(" · ");
        return html`
            <button type="button" title=${`Sessions and hosts (${MAC ? "Cmd" : "Ctrl"}-Shift-P)`} aria-label=${`Sessions and hosts ${host}`} aria-haspopup="dialog"
                @click=${() => this.dispatchEvent(new Event("places"))}>${hostIcon}${host}</button>
            <span role="status">${left}</span>
            <span>${right.map((part, i) => html`${i ? " · " : nothing}${part}`)}</span>`;
    }
}

customElements.define("rag-status", StatusElement);
