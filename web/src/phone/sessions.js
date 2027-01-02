/**
 * <rag-sessions>: the host's sessions, those that wait for the user first. The
 * app has to be asked for them, so while it's in view, the list asks every few
 * seconds.
 *
 * @typedef {import("../app/app-protocol").Listed} Listed
 */
import {LitElement, html, nothing} from "lit";
import {listSessions} from "../app/app.js";
import {shortDir} from "../console/session.js";
import {formatDuration} from "../console/time.js";
import {computer, label} from "./look.js";

/** How often it asks, in ms. */
const OFTEN = 3000;

const GROUPS = /** @type {const} */ ({waiting: "Waiting for you", running: "Running", idle: "At the prompt"});

/** @param {Listed} s @returns {keyof typeof GROUPS} */
const groupOf = ({activity, command, agent}) => activity?.state === "blocked" ? "waiting" : (agent ? activity?.state === "working" : command) ? "running" : "idle";

/** When it last began or ended something, in ms since the epoch. @param {Listed} s */
const changed = ({activity, last, started}) => activity?.since || last?.ended || last?.started || started || 0;

export class SessionsElement extends LitElement {
    /** @param {() => void} failed called if they can't be listed */
    constructor(failed) {
        super();
        this.failed = failed;
        /** @type {Listed[] | null} null until it's known */
        this.sessions = null;
        /** The user's home folder. */
        this.home = "";
        this.problem = "";
        this.timer = 0;
        this.refresh = this.refresh.bind(this);
    }

    createRenderRoot() {
        return this;
    }

    connectedCallback() {
        super.connectedCallback();
        this.refresh();
        this.timer = setInterval(this.refresh, OFTEN);
        document.addEventListener("visibilitychange", this.refresh);
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        clearInterval(this.timer);
        document.removeEventListener("visibilitychange", this.refresh);
    }

    async refresh() {
        if (document.visibilityState !== "visible") return;
        try {
            const {sessions, home = ""} = await listSessions();
            this.home = home;
            // One that's closing is a window's that has closed, or not opened.
            this.sessions = sessions.filter((s) => !s.closing).sort((a, b) => changed(b) - changed(a));
            this.problem = "";
        } catch (e) {
            // What the browser says of having no connection is no help.
            this.problem = e instanceof TypeError ? `${computer()} can't be reached.` : e instanceof Error ? e.message : String(e);
            this.failed();
        }
        this.requestUpdate();
    }

    render() {
        const {sessions, problem} = this;
        return html`
            <div class="list">
                <h1>${computer()}</h1>
                ${problem ? html`<p class="problem" role="status">${problem}</p>` : nothing}
                ${sessions && !sessions.length && !problem ? html`<p>No sessions are running.</p>` : nothing}
                ${Object.entries(GROUPS).map(([group, title]) => {
                    const those = sessions?.filter((s) => groupOf(s) === group) ?? [];
                    return those.length ? html`<section class=${group}><h2>${title}</h2>${those.map((s) => row(s, this.home))}</section>` : nothing;
                })}
            </div>
            <footer><a class="new" href="#new">${label("New session")}</a></footer>`;
    }
}

/** @param {Listed} s @param {string} home */
function row(s, home) {
    const {id, agent, command, activity, last} = s;
    const ran = command || last?.command;
    const folder = shortDir(s.dir ?? "", home);
    // One asked for with echo off may have no words for it.
    const asks = activity?.text || (activity?.kind === "auth" ? "Asks for something hidden, such as a password" : activity?.kind === "permission" ? "Asks for permission" : folder);
    return html`<a class="session ${agent ? "agent" : ""}" href="#${new URLSearchParams({session: id, ...agent ? {agent} : {}})}">
        <span class="text ${ran ? "" : "none"}">${ran || (agent ? "New conversation" : s.shell)}</span>
        <span class="detail">${activity?.state === "blocked" ? asks : [agent ? "Agent" : "", folder].filter(Boolean).join(" · ")}${!command && last ? html` · ${ended(last)}` : nothing}</span>
        <time>${ago(Date.now() - changed(s))}</time>
    </a>`;
}

/** How a command ended, and how long it took. @param {NonNullable<Listed["last"]>} last */
function ended({code, started, ended = started}) {
    return code ? html`<span class="failed">exit ${code}</span>` : `done, ${formatDuration(ended - started)}`;
}

/** How long, briefly: "4 min". @param {number} ms */
function ago(ms) {
    const minutes = ms / 60_000;
    const [n, unit] = minutes < 60 ? [minutes, "minute"] : minutes < 48 * 60 ? [minutes / 60, "hour"] : [minutes / 60 / 24, "day"];
    return n < 1 ? "now" : new Intl.NumberFormat("en", {style: "unit", unit, unitDisplay: "short", maximumFractionDigits: 0, roundingMode: "floor"}).format(n);
}

customElements.define("rag-sessions", SessionsElement);
