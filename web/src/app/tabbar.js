/**
 * <rag-tabbar>: the bar the window's tabs are in, with what's beside them: the
 * host's sessions, a new tab, and the window's buttons. It's the window's
 * title bar, or under the bar that is (navbar.js), as the platform's style sheet
 * has it.
 */
import {LitElement, html} from "lit";
import {keyFor} from "./app-keymap.js";
import {keepFocus, toolButton} from "../ui/buttons.js";
import {tip} from "../ui/platform.js";
import {windowButtons} from "./title-bar.js";

/* The bar that's the title bar has these two: the style sheets show one of each. */

/**
 * Opens a tab; right-clicked, a menu of what else it could open.
 * @param {() => void} run
 * @param {(e: MouseEvent) => void} menu
 */
export const newTabButton = (run, menu) => toolButton({icon: "new-tab", kind: "new", name: "New tab", title: tip("New tab", keyFor("newTab")), run, menu: (e) => {
    e.preventDefault();
    menu(e);
}});

/**
 * Lists the host's other sessions, and says how many have no window.
 * @param {import("./places.js").Places} places
 * @param {import("../ui/picker.js").PickerElement} list
 */
export function sessionsButton(places, list) {
    const detached = places.detached.length;
    return toolButton({icon: "sessions", name: `Sessions${detached ? `, ${detached} detached` : ""}`, text: detached || "", opens: list, run: (e) => {
        places.listSessions();
        list.under(/** @type {HTMLElement} */ (e.currentTarget));
    }});
}

export class TabbarElement extends LitElement {
    /**
     * @param {import("../ui/tab-strip.js").TabStripElement<any>} strip
     * @param {import("./places.js").Places} places
     * @param {import("../ui/picker.js").PickerElement} sessions the list of them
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

customElements.define("rag-tabbar", TabbarElement);
