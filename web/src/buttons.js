/**
 * The buttons that are by the tabs where those are the title bar, and in the
 * bar where that is: both have them, and the style sheets show one.
 */
import {html} from "lit";
import {symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {tip} from "./platform.js";

/**
 * Opens a tab; right-clicked, a menu of what else it could open.
 * @param {() => void} open
 * @param {(e: MouseEvent) => void} menu
 */
export const newTabButton = (open, menu) => html`
    <button type="button" class="tool new" title=${tip("New tab", keyFor("newTab"))} aria-label="New tab"
        @mousedown=${keepFocus} @click=${open} @contextmenu=${(/** @type {MouseEvent} */ e) => {
            e.preventDefault();
            menu(e);
        }}>${symbol("new-tab")}</button>`;

/**
 * Lists the host's other sessions, and says how many have no window.
 * @param {import("./places.js").Places} places
 * @param {import("./picker.js").PickerElement} list
 */
export function sessionsButton(places, list) {
    const detached = places.detached.length;
    const name = `Sessions${detached ? `, ${detached} detached` : ""}`;
    return html`
        <button type="button" class="tool sessions" title=${tip(name)} aria-label=${name} aria-haspopup="listbox" .popoverTargetElement=${list}
            @mousedown=${keepFocus} @click=${(/** @type {MouseEvent} */ e) => {
                places.listSessions();
                list.under(/** @type {HTMLElement} */ (e.currentTarget));
            }}>${symbol("sessions")}${detached || ""}</button>`;
}

/**
 * Lists the host's ports that are forwarded.
 * @param {import("./places.js").Places} places
 * @param {import("./picker.js").PickerElement} list
 */
export function portsButton(places, list) {
    const ports = new Intl.ListFormat("en").format(places.ports.map((p) => String(p.there)));
    const name = `Forwarding ${places.ports.length > 1 ? "ports" : "port"} ${ports} from ${places.host}`;
    return html`
        <button type="button" class="tool ports" title=${name} aria-label=${name} aria-haspopup="listbox" .popoverTargetElement=${list}
            @mousedown=${keepFocus} @click=${(/** @type {MouseEvent} */ e) => {
                places.listPorts();
                list.under(/** @type {HTMLElement} */ (e.currentTarget));
            }}>${symbol("ports")}</button>`;
}

/**
 * For a button's mousedown: clicking it leaves the focus where the user
 * types, as the platform's toolbars do.
 * @param {Event} e
 */
export function keepFocus(e) {
    e.preventDefault();
}
