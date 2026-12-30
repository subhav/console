/**
 * The buttons of the window's parts. Those by the tabs, where the tabs are the
 * title bar, are in the bar where that is: both have them, and the style sheets
 * show one.
 */
import {html, nothing} from "lit";
import {symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {tip} from "./platform.js";

/**
 * One with only an icon.
 * @param {object} of
 * @param {Parameters<typeof symbol>[0]} of.icon
 * @param {string} of.name what it does
 * @param {string} [of.title] its tooltip, if that's not its name
 * @param {string} [of.kind] what the style sheets know it by, if that's not its icon
 * @param {string | number} [of.text] beside its icon
 * @param {(e: MouseEvent) => void} [of.run]
 * @param {import("./menu.js").MenuElement | import("./picker.js").PickerElement} [of.opens] a menu, or a list
 * @param {(e: MouseEvent) => void} [of.menu] opens one, right-clicked
 * @param {boolean} [of.on] whether what it turns on and off is on
 */
export const toolButton = ({icon, name, title = tip(name), kind = icon, text = "", run, opens, menu, on}) => html`
    <button type="button" class="tool ${kind}" title=${title} aria-label=${name} aria-pressed=${on === undefined ? nothing : String(on)} aria-haspopup=${opens ? opens.role === "menu" ? "menu" : "listbox" : nothing}
        .popoverTargetElement=${opens ?? null} @click=${run} @contextmenu=${menu}>${symbol(icon)}${text}</button>`;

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
 * Lists the host's other sessions, and says how many have no window; or
 * opens the sidebar, which has them, and closes it.
 * @param {import("./places.js").Places} places
 * @param {import("./picker.js").PickerElement} list
 * @param {import("./sidebar.js").SidebarElement} [sidebar]
 */
export function sessionsButton(places, list, sidebar) {
    if (sidebar?.open) return toolButton({icon: "sessions", name: "Sessions", title: tip("Hide sidebar"), on: true, run: () => sidebar.toggle()});
    const detached = places.detached.length, needing = places.needing.length;
    const name = ["Sessions", detached && `${detached} detached`, needing && `${needing} to look at`].filter(Boolean).join(", ");
    return toolButton({icon: "sessions", kind: `sessions ${needing ? "needing" : ""}`, name, text: detached || "", ...sidebar ? {title: tip("Show sidebar"), on: false, run: () => sidebar.toggle()} : {opens: list, run: (e) => {
        places.listSessions();
        list.under(/** @type {HTMLElement} */ (e.currentTarget));
    }}});
}

/**
 * Lists the host's ports that are forwarded.
 * @param {import("./places.js").Places} places
 * @param {import("./picker.js").PickerElement} list
 */
export function portsButton(places, list) {
    const ports = new Intl.ListFormat("en").format(places.ports.map((p) => String(p.there)));
    const name = `Forwarding ${places.ports.length > 1 ? "ports" : "port"} ${ports} from ${places.host}`;
    return toolButton({icon: "ports", name, title: name, opens: list, run: (e) => {
        places.listPorts();
        list.under(/** @type {HTMLElement} */ (e.currentTarget));
    }});
}

/**
 * For the mousedown of a part of the window: clicking it leaves the focus
 * where the user types, as the platform's toolbars do.
 * @param {Event} e
 */
export function keepFocus(e) {
    if (!(e.target instanceof HTMLInputElement)) e.preventDefault();
}
