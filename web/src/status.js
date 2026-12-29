/**
 * <rag-status>: the status bar of a browser's tab. On the left, a button for
 * other places to be, which names the machine if it's another, and says how
 * many sessions there have no window; and the folder commands run in, or
 * what's wrong (disconnected, the shell didn't start). On the right, the
 * modes that change what keys do, the shell's state worth showing (its venv,
 * say), and the shell.
 */
import {LitElement, html, nothing} from "lit";
import {disconnectedIcon, hostIcon, ring, stateIcon} from "./icons.js";
import {keyFor} from "./keymap.js";
import {statusIn} from "./settings-file.js";

export class StatusElement extends LitElement {
    /**
     * @param {import("./places.js").Places} places
     * @param {() => void} palette shows it
     */
    constructor(places, palette) {
        super();
        this.places = places;
        this.palette = palette;
        /** @type {import("./tab.js").Tab | undefined} whose it is */
        this.tab = undefined;
    }

    createRenderRoot() {
        return this;
    }

    render() {
        if (!this.tab) return nothing;
        const {session: s, client} = this.tab;
        const detached = this.places.detached.length;
        const {state} = s;
        const problem = state.is === "starting" && state.problem;
        const away = state.is === "away", lost = state.is === "lost";
        const left = problem
            ? html`<span class="problem" title=${problem}>${problem}</span>`
            : s.shellName ? html`<span title=${s.dir}>${s.short(s.dir)}</span>` : "…";
        const right = [
            ...client.modes,
            ...s.status.filter((st) => statusIn("bar").includes(st.name)).map((st) => html`<span title=${st.name}>${stateIcon(st)}${st.text}</span>`),
            ...s.shellName ? [html`<span class="shell">${s.shellName}</span>`] : [],
        ];
        const host = [s.host, detached ? `${detached} detached` : ""].filter(Boolean).join(" · ");
        return html`
            <button type="button" title=${away || lost ? s.why : `Sessions and hosts (${keyFor("palette")})`} aria-busy=${String(away)} aria-label=${`Sessions and hosts ${host}`} aria-haspopup="dialog"
                @click=${this.palette}>${away ? ring : lost ? disconnectedIcon : hostIcon}${host}</button>
            <span role="status">${left}</span>
            <span>${right.map((part, i) => html`${i ? " · " : nothing}${part}`)}</span>`;
    }
}

customElements.define("rag-status", StatusElement);
