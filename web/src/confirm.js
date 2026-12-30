/** An alert that asks before opening a program, laid out as the platform's own are. */
import {html} from "lit";
import {showDialog} from "./dialog.js";
import {conventions} from "./platform.js";

/**
 * Asks whether to open a program that a link in output names, by its own
 * name: the link's text could be any. Cancel is last on Windows, and first
 * elsewhere. It's what Enter does, but on a Mac, where it's never the default:
 * there, nothing is.
 * @param {string} path
 * @returns {Promise<boolean>} whether to
 */
export async function confirmProgram(path) {
    // Nor may what can't be seen in a name have it look like another.
    const seen = path.replace(/\p{C}/gu, "\u{fffd}");
    const cancel = html`<button class="push cancel" value="" ?autofocus=${conventions.enterCancels}>Cancel</button>`;
    const open = html`<button class="push" value="open">Open</button>`;
    return await showDialog(html`
        <dialog class="alert" role="alertdialog" aria-labelledby="alert-title" aria-describedby="alert-text">
            <div class="message">
                <h1 id="alert-title">${`Open “${seen.split("/").at(-1)}”?`}</h1>
                <div id="alert-text"><p>This is a program, and opening it could run it.</p><p class="detail">${seen}</p></div>
            </div>
            <form method="dialog" class="buttons">${conventions.actionFirst ? [open, cancel] : [cancel, open]}</form>
        </dialog>`) === "open";
}
