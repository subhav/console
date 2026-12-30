/**
 * <rag-status>: the status bar of a browser's tab. On the left, a button for
 * other places to be, which names the machine if it's another, and says how
 * many sessions there have no window; and the folder commands run in, or
 * what's wrong (disconnected, the shell didn't start). On the right, the
 * modes that change what keys do, the shell's state worth showing (its venv,
 * say), and the shell; or the agent.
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
        const {tab} = this;
        const {problem} = tab;
        const detached = this.places.detached.length;
        const busy = tab.reach === "busy", lost = tab.reach === "lost";
        const left = problem
            ? html`<span class="problem" title=${problem}>${problem}</span>`
            : tab.dir ? html`<span title=${tab.dir}>${tab.short(tab.dir)}</span>` : "…";
        const right = [
            ...tab.shown.map((st) => html`<span title=${st.name ?? nothing}>${stateIcon(st)}${st.text}</span>`),
            ...tab.program ? [html`<span class="shell">${tab.program}</span>`] : [],
        ];
        const host = [tab.host, detached ? `${detached} detached` : ""].filter(Boolean).join(" · ");
        return html`
            <button type="button" title=${busy || lost ? tab.why : `Sessions and hosts (${keyFor("palette")})`} aria-busy=${String(busy)} aria-label=${`Sessions and hosts ${host}`} aria-haspopup="dialog"
                @click=${this.palette}>${busy ? ring : lost ? disconnectedIcon : hostIcon}${host}</button>
            <span role="status">${left}</span>
            <span>${right.map((part, i) => html`${i ? " · " : nothing}${part}`)}</span>`;
    }
}

customElements.define("rag-status", StatusElement);
