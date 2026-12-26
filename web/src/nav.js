/**
 * <rag-nav>: the bar about the tab in front, under the tabs, or in the
 * window's title bar with them under it, as the platform's style sheet has
 * it: the host's sessions, and a new tab, if those aren't by the tabs; its
 * address; the ports forwarded from the host, while there are any; what
 * finds text in it; and the window's menu.
 *
 * The address is the host, if it's not the user's machine, and the folder
 * commands run in. It's edited as one, "devbox:~/src": from the folder, that
 * much is selected, to go to another, which runs no command; from the host's
 * button, all of it, to go to another host, in a window of its own. Before
 * anything's typed, the one offers folders the shell has been in, and the
 * other, the hosts there are (places.js). What's typed may be
 * either, so each row says what it does; the first is what Enter does.
 * At its end is the shell's state worth showing (the repo's branch, say).
 *
 */
import {LitElement, html, nothing} from "lit";
import {keepFocus, newTabButton, portsButton, sessionsButton} from "./buttons.js";
import {ring, stateIcon, symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {platform, tip} from "./platform.js";
import {windowButtons} from "./title-bar.js";

const canvas = document.createElement("canvas").getContext("2d");

export class NavElement extends LitElement {
    /**
     * @param {import("./menu.js").MenuElement} menu the window's
     * @param {import("./places.js").Places} places where one can go from it
     * @param {import("./picker.js").PickerElement} sessions the list of them
     * @param {import("./picker.js").PickerElement} ports and of the host's that are forwarded
     * @param {object} on
     * @param {() => void} on.find
     * @param {() => void} on.newTab
     * @param {(e: MouseEvent) => void} on.newMenu
     * @param {(text: string) => void} on.note
     * @param {import("./window.js").Frame} [frame] if the page draws the title bar
     */
    constructor(menu, places, sessions, ports, on, frame) {
        super();
        this.menu = menu;
        this.sessions = sessions;
        this.ports = ports;
        this.on = on;
        this.frame = frame;
        /** @type {import("./client.js").Client | null} the console in front */
        this.client = null;
        this.places = places;
        this.fitted = new ResizeObserver(() => this.fit());
    }

    createRenderRoot() {
        return this;
    }

    get input() {
        return /** @type {HTMLInputElement} */ (this.querySelector("input"));
    }

    get session() {
        return /** @type {import("./client.js").Client} */ (this.client).session;
    }

    firstUpdated() {
        this.menu.under(/** @type {HTMLElement} */ (this.querySelector(".more")));
        this.fitted.observe(this.input);
    }

    updated() {
        this.fit();
    }

    /** The folder, home as ~. */
    get path() {
        return this.session.short(this.session.dir);
    }

    /** What's before it, in full: the host, if it has a name. */
    get prefix() {
        const {host} = this.places;
        return host ? `${host}:` : "";
    }

    /**
     * Shows the path, unless it's being edited: what's cut, if it doesn't
     * fit, is from its middle, as where it ends says the most.
     */
    fit() {
        const {input, path} = this;
        if (!canvas) return;
        const style = getComputedStyle(input);
        canvas.font = `${style.fontSize} ${style.fontFamily}`;
        const room = input.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
        const fits = (/** @type {string} */ s) => canvas.measureText(s).width <= room;
        const parts = path.split("/");
        let shown = path;
        for (let i = 2; i < parts.length && !fits(shown); i++) shown = [parts[0], "…", ...parts.slice(i)].join("/");
        if (input.value !== shown) input.value = shown;
    }

    render() {
        const {client} = this;
        if (!client) return nothing;
        const s = client.session;
        const {places} = this;
        const host = places.remote ? places.host : "";
        // Here, a shell starts at once.
        const busy = s.state.is === "away" || s.state.is === "starting" && places.remote;
        const lost = s.state.is === "lost";
        const newTab = newTabButton(this.on.newTab, this.on.newMenu);
        return html`
            ${windowButtons(this.frame, "left")}
            ${sessionsButton(this.places, this.sessions)}
            ${platform === "mac" ? nothing : newTab}
            <div class="address">
                <button type="button" class="host" title=${busy || lost ? s.why : tip("Connect to another host")} aria-label=${`Host ${host}`} aria-busy=${String(busy)}
                    @mousedown=${keepFocus}>${busy ? ring : symbol(lost ? "disconnected" : "host")}${host}</button>
                <input type="text" readonly aria-label="Address" title=${s.dir}>
                <span class="states" @mousedown=${keepFocus}>
                    ${client.modes.map((m) => html`<span>${m}</span>`)}
                    ${s.status.map((st) => html`<span class=${st.icon === "vcs" ? "vcs" : ""} title=${st.name}>${stateIcon(st)}${st.text}</span>`)}
                </span>
            </div>
            ${places.ports.length ? portsButton(places, this.ports) : nothing}
            <span class="tools">
            <button type="button" class="tool search" title=${tip("Find", keyFor("find"))} aria-label="Find"
                @mousedown=${keepFocus} @click=${this.on.find}>${symbol("search")}</button>
            ${platform === "mac" ? newTab : nothing /* what makes a new one is at the end there */}
            <button type="button" class="tool more" title="Menu" aria-label="Menu" aria-haspopup="menu" .popoverTargetElement=${this.menu}
                @mousedown=${keepFocus}>${symbol("more")}</button>
            </span>
            ${windowButtons(this.frame, "right")}`;
    }
}

customElements.define("rag-nav", NavElement);
