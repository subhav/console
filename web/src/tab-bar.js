/**
 * <rag-tabs>: the bar the window's tabs are in, with what's beside them: the
 * host's sessions, a new tab, and the window's buttons. It's the window's
 * title bar, or under the bar that is (nav.js), as the platform's style sheet
 * has it.
 */
import {LitElement, html} from "lit";
import {newTabButton, sessionsButton} from "./bar-buttons.js";
import {keepFocus} from "./ui/buttons.js";
import {windowButtons} from "./title-bar.js";

export class TabBarElement extends LitElement {
    /**
     * @param {import("./ui/tab-strip.js").TabStripElement<any>} strip
     * @param {import("./places.js").Places} places
     * @param {import("./sidebar.js").SessionsElement} sessions the list of them
     * @param {object} on
     * @param {() => void} on.newTab
     * @param {(e: MouseEvent) => void} on.newMenu
     * @param {import("./window.js").Frame} [frame] if the page draws the title bar
     */
    constructor(strip, places, sessions, on, frame) {
        super();
        this.strip = strip;
        this.places = places;
        this.sessions = sessions;
        this.on = on;
        this.frame = frame;
        this.addEventListener("mousedown", keepFocus);
    }

    createRenderRoot() {
        return this;
    }

    render() {
        return html`
            ${windowButtons(this.frame, "left")}
            ${sessionsButton(this.places, this.sessions)}
            ${this.strip}
            ${newTabButton(this.on.newTab, this.on.newMenu)}
            <div class="rest"></div>
            ${windowButtons(this.frame, "right")}`;
    }
}

customElements.define("rag-tabs", TabBarElement);
