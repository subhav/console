/** The keyboard shortcuts most worth knowing, on one sheet: keymap.js has which. */
import {html} from "lit";
import {showDialog} from "./dialog.js";
import {symbol} from "./icons.js";
import {CHEAT_SHEET, keyFor} from "./keymap.js";
import {menuText} from "./platform.js";

/** Shows it. @param {boolean} tabs whether the window has tabs */
export function showCheatSheet(tabs) {
    return showDialog(html`
        <dialog class="cheat-sheet" aria-labelledby="cheat-sheet" closedby="any">
            <form method="dialog" class="window-buttons"><button class="close" aria-label="Close">${symbol("close-window")}</button></form>
            <h1 id="cheat-sheet">${menuText("Keyboard shortcuts")}</h1>
            <div class="groups">${CHEAT_SHEET.filter((g) => tabs || !g.tabs).map(({title, keys}) => html`
                <section>
                    <h2>${menuText(title)}</h2>
                    <dl>${Object.entries(keys).filter(([action]) => keyFor(action)).map(([action, name]) => html`
                        <div><dt>${name}</dt><dd><kbd>${keyFor(action)}</kbd></dd></div>`)}
                    </dl>
                </section>`)}
            </div>
            <form method="dialog" class="buttons"><button class="push">Close</button></form>
        </dialog>`);
}

/** Closes it, if it's open. @returns {boolean} whether it was */
export function closeCheatSheet() {
    const open = /** @type {HTMLDialogElement | null} */ (document.querySelector(".cheat-sheet[open]"));
    open?.close();
    return Boolean(open);
}
