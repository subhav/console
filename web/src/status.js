/**
 * <rag-status>: the status bar. On the left, where commands run (the
 * folder, and the machine if it's another); in its place, briefly, a note
 * like "Copied", or what's wrong (disconnected, the shell didn't start). On
 * the right, the modes that change what keys do, the shell's state worth
 * showing (its venv, say), and the shell.
 */
import {LitElement, html, nothing} from "lit";

/** How long a note shows. */
const NOTICE_MS = 2000;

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
              : s.shellName ? html`<span title=${s.dir}>${s.where()}</span>` : "…";
        const right = [
            ...this.modes().map((m) => html`${m}`),
            ...s.status.map((st) => html`<span title=${st.name}>${st.text}</span>`),
        ];
        if (s.shellName) right.push(html`<span class="shell">${s.shellName}</span>`);
        return html`
            <span role="status">${left}</span>
            <span>${right.map((part, i) => html`${i ? " · " : nothing}${part}`)}</span>`;
    }
}

customElements.define("rag-status", StatusElement);
