/**
 * Dialogs in the window, as markup: a <dialog>, closed by the buttons of a
 * <form method="dialog"> in it, or as its closedby says. As it opens, what's
 * marked autofocus in it has the focus, or if nothing is, the dialog itself: not
 * what's first in it, which would have a ring around it. How it looks is the
 * style sheets' to say.
 */
import {html, render} from "lit";
import {buttonRow} from "./buttons.js";
import {gone} from "./floats.js";
import {symbol} from "./icons.js";
import {menuText} from "./platform.js";

/**
 * Shows one, till it's closed.
 * @param {import("lit").TemplateResult} markup
 * @returns {Promise<string>} the value of the button that closed it; "" if none did
 */
export async function showDialog(markup) {
    const place = document.createElement("div");
    render(markup, place);
    document.body.append(place);
    const dialog = /** @type {HTMLDialogElement} */ (place.querySelector("dialog"));
    dialog.classList.add("float");
    dialog.tabIndex = -1;
    dialog.showModal();
    if (!dialog.querySelector("[autofocus]")) dialog.focus();
    dialog.scrollTop = 0; // from the button at its foot, which had the focus first
    await new Promise((closed) => dialog.addEventListener("close", closed));
    void gone(dialog).then(() => place.remove());
    return dialog.returnValue;
}

/**
 * Shows one that only tells: a title, and what's under it, which scrolls if
 * there isn't room. What closes it is a button at its foot, or one as a window
 * has, by the platform; or Escape, or a click outside it.
 * @param {string} kind its class, for the style sheets
 * @param {string} title
 * @param {import("lit").TemplateResult | HTMLElement} body
 */
export function showInfo(kind, title, body) {
    return showDialog(html`
        <dialog class="info ${kind}" aria-labelledby="info-title" closedby="any">
            <form method="dialog" class="window-buttons"><button class="close" aria-label="Close">${symbol("close-window")}</button></form>
            <h1 id="info-title">${menuText(title)}</h1>
            <div class="body">${body}</div>
            <form method="dialog">${buttonRow({text: "Close"})}</form>
        </dialog>`);
}
