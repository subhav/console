/**
 * <rag-status>: the status bar. What the session is doing (the shell, the
 * foreground program, whether it reads keys), the connection and folder,
 * and brief notes like "Copied".
 */
import {LitElement, html, nothing} from "lit";

/** How long a note shows. */
const NOTICE_MS = 2000;

export class StatusElement extends LitElement {
    /** @param {import("./session.js").Session<any>} session */
    constructor(session) {
        super();
        this.session = session;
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
        const session = this.session;
        const job = session.running?.job;
        return html`
            <span role="status">${this.notice ? html`<span class="notice">${this.notice}</span>` : nothing}${
                session.shellName || (session.problem ? html`<span class="problem" title=${session.problem}>${session.problem}</span>` : "…")}${!job ? nothing : job.pgid === 0
                ? html` · <span title="Bash is running a builtin, function or loop">running in bash</span>`
                : html` · <span title=${`Foreground process group ${job.pgid}`}>running ${job.name || `group ${job.pgid}`}</span>`}${
                session.raw
                ? html` · <span title="This program reads keys: they go to it as you type.">reads keys</span>`
                : nothing}</span>
            <span>${session.connected ? `Connected · ${session.dir}` : "Disconnected"}</span>`;
    }
}

customElements.define("rag-status", StatusElement);
