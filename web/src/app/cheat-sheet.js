/** The keyboard shortcuts most worth knowing, on one sheet: app-keymap.js has which. */
import {html, nothing} from "lit";
import {showInfo} from "../ui/dialog.js";
import {CHEAT_SHEET, keyFor} from "./app-keymap.js";
import {menuText} from "../ui/platform.js";

/** Shows it. @param {boolean} tabs whether the window has tabs */
export function showCheatSheet(tabs) {
    return showInfo("cheat-sheet", "Keyboard shortcuts", html`<div class="columns">${CHEAT_SHEET.filter((g) => tabs || !g.tabs).map(({title, rows}) => html`
        <section>
            <h2>${menuText(title)}</h2>
            <dl>${rows.map(([name, ...actions]) => row(name, actions.map(keyFor).filter(Boolean)))}</dl>
        </section>`)}</div>`);
}

/** One, if it has a key on this platform. @param {string} name @param {string[]} keys */
const row = (name, keys) => keys.length ? html`<div><dt>${name}</dt><dd>${keys.map((key) => html`<kbd>${key}</kbd>`)}</dd></div>` : nothing;

/** Closes it, if it's open. @returns {boolean} whether it was */
export function closeCheatSheet() {
    const open = /** @type {HTMLDialogElement | null} */ (document.querySelector(".cheat-sheet[open]"));
    open?.close();
    return Boolean(open);
}
