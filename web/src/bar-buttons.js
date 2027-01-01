/**
 * What's in the window's bars: the buttons for its tabs, and the host's sessions
 * and ports, and the parts of a tab's state. Those by the tabs, where the tabs are
 * the title bar, are in the bar where that is: both have them, and the style
 * sheets show one.
 */
import {html, nothing} from "lit";
import {keyFor} from "./app-keymap.js";
import {toolButton} from "./ui/buttons.js";
import {tip} from "./ui/platform.js";
import {stateIcon} from "./shell-icons.js";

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
 * Lists the host's other sessions, and says how many have no window; or,
 * with a sidebar, opens and closes that.
 * @param {import("./places.js").Places} places
 * @param {import("./sidebar.js").SessionsElement} list
 */
export function sessionsButton(places, list) {
    const detached = places.detached.length, needing = places.needing.length;
    const {docked, pushes} = list;
    const name = ["Sessions", detached && `${detached} detached`, needing && `${needing} to look at`].filter(Boolean).join(", ");
    return toolButton({icon: "sessions", kind: `sessions ${needing && !docked ? "needing" : ""}`, name, text: docked ? "" : detached || "", on: pushes ? docked : undefined, opens: pushes ? undefined : list, run: (e) => {
        places.listSessions();
        if (pushes) list.toggle();
        else list.under(/** @type {HTMLElement} */ (e.currentTarget));
    }});
}

/**
 * Lists the host's ports that are forwarded.
 * @param {import("./places.js").Places} places
 * @param {import("./ui/picker.js").PickerElement} list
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
 * A part of a tab's state, at the end of the address or in the status bar: with
 * a menu of what else it could be, if the user has a say in that.
 * @param {import("./tab.js").Shown} part
 */
export function statePart({name, text, icon, title = name, menu}) {
    const kind = icon === "vcs" ? "vcs" : "";
    return menu
        ? html`<button type="button" class=${kind} title=${title ?? nothing} aria-label=${`${name}: ${text}`} aria-haspopup="menu" .popoverTargetElement=${menu}
            @click=${(/** @type {MouseEvent} */ e) => menu.under(/** @type {HTMLElement} */ (e.currentTarget))}>${stateIcon({icon})}<span>${text}</span></button>`
        : html`<span class=${kind} title=${title ?? nothing}>${stateIcon({icon})}${text}</span>`;
}
