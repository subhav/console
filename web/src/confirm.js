/**
 * An alert that asks before opening a program: a dialog in the window, laid
 * out as the platform's own are.
 */
import {html, render} from "lit";
import {platform} from "./platform.js";

/**
 * Asks whether to open a program that a link in output names, by its own
 * name: the link's text could be any. Cancel is last on Windows, and first
 * elsewhere. It's what Enter does, but on a Mac, where it's never the default:
 * there, nothing is.
 * @param {string} path
 * @returns {Promise<boolean>} whether to
 */
export function confirmProgram(path) {
    // Nor may what can't be seen in a name have it look like another.
    const seen = path.replace(/\p{C}/gu, "\u{fffd}");
    const dialog = document.createElement("dialog");
    dialog.className = "dialog alert";
    dialog.role = "alertdialog";
    dialog.setAttribute("aria-labelledby", "alert-title");
    dialog.setAttribute("aria-describedby", "alert-text");
    dialog.tabIndex = -1;
    const cancel = html`<button class="cancel" value="">Cancel</button>`;
    const go = html`<button value="go">Open</button>`;
    render(html`
        <div class="message">
            <h1 id="alert-title">${`Open “${seen.split("/").at(-1)}”?`}</h1>
            <div id="alert-text"><p>This is a program, and opening it could run it.</p><p class="detail">${seen}</p></div>
        </div>
        <form method="dialog" class="buttons">${platform === "windows" ? [go, cancel] : [cancel, go]}</form>`, dialog);
    document.body.append(dialog);
    dialog.showModal();
    const first = platform === "mac" ? dialog : /** @type {HTMLElement} */ (dialog.querySelector(".cancel"));
    first.focus();
    return new Promise((resolve) => dialog.addEventListener("close", () => {
        dialog.remove();
        resolve(dialog.returnValue === "go");
    }));
}
