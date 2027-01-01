/**
 * The buttons of the window's parts. Those by the tabs, where the tabs are the
 * title bar, are in the bar where that is: both have them, and the style sheets
 * show one.
 */
import {html, nothing} from "lit";
import {stateIcon, symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {conventions, menuText, tip} from "./platform.js";

/**
 * One that looks like a button: with words, to press.
 * @typedef {object} Push
 * @property {string} text
 * @property {string} [value] what closing a dialog with it says
 * @property {boolean} [usual] whether it's what most would press
 * @property {boolean} [focus] whether it has the focus as what it's in opens
 * @property {boolean} [sends] whether it sends the form it's in, as Enter in a field does the first that would
 * @property {() => void} [run] what else it does
 */

/** @param {Push} push */
export const pushButton = ({text, value = "", usual = false, focus = false, run, sends = !run}) => html`
    <button type=${sends ? "submit" : "button"} class="push ${usual ? "usual" : ""}" value=${value} ?autofocus=${focus} @click=${run ?? nothing}>${menuText(text)}</button>`;

/** Those at the foot of something, in the platform's order. @param {...Push} all the main one first */
export const buttonRow = (...all) => html`<div class="buttons">${(conventions.actionFirst ? all : all.toReversed()).map(pushButton)}</div>`;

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

/**
 * For the mousedown of a part of the window: clicking it leaves the focus
 * where the user types, as the platform's toolbars do.
 * @param {Event} e
 */
export function keepFocus(e) {
    if (!(e.target instanceof HTMLInputElement)) e.preventDefault();
}
