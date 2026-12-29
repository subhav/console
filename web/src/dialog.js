/**
 * Dialogs in the window, as markup: a <dialog>, closed by the buttons of a
 * <form method="dialog"> in it, or as its closedby says. As it opens, what's
 * marked autofocus in it has the focus, or if nothing is, the dialog itself: not
 * what's first in it, which would have a ring around it. How it looks is the
 * style sheets' to say.
 */
import {render} from "lit";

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
    dialog.tabIndex = -1;
    dialog.showModal();
    if (!dialog.querySelector("[autofocus]")) dialog.focus();
    await new Promise((closed) => dialog.addEventListener("close", closed));
    void Promise.allSettled(dialog.getAnimations().map((a) => a.finished)).then(() => place.remove()); // it may fade
    return dialog.returnValue;
}
