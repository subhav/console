/** An alert that asks before something's done, laid out as the platform's own are. */
import {html, nothing} from "lit";
import {buttonRow} from "./buttons.js";
import {showDialog} from "./dialog.js";
import {conventions} from "./platform.js";

/**
 * Asks whether to do something that could do harm. Cancel is last on Windows, and
 * first elsewhere. It's what Enter does, but on a Mac, where it's never the
 * default: there, nothing is.
 * @param {object} what
 * @param {string} what.title the question
 * @param {string} what.text why it's asked
 * @param {string} [what.detail] what it's about, in full
 * @param {string} what.action what the button that does it says
 * @returns {Promise<boolean>} whether to
 */
export async function confirmed({title, text, detail, action}) {
    const byEnter = conventions.enterCancels;
    return await showDialog(html`
        <dialog class="alert" role="alertdialog" aria-labelledby="alert-title" aria-describedby="alert-text">
            <div class="message">
                <h1 id="alert-title">${title}</h1>
                <div id="alert-text"><p>${text}</p>${detail ? html`<p class="detail">${detail}</p>` : nothing}</div>
            </div>
            <form method="dialog">${buttonRow({text: action, value: "do"}, {text: "Cancel", usual: byEnter, focus: byEnter})}</form>
        </dialog>`) === "do";
}
