/** Buttons, as the platform has them: to press, a row of those, and with only an icon. */
import {html, nothing} from "lit";
import {symbol} from "./icons.js";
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
 * For the mousedown of a part of the window: clicking it leaves the focus
 * where the user types, as the platform's toolbars do.
 * @param {Event} e
 */
export function keepFocus(e) {
    if (!(e.target instanceof HTMLInputElement)) e.preventDefault();
}
