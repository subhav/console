/**
 * A sheet: a menu at the bottom of the screen, as phones have them, of what can
 * be done with what's named at its top.
 *
 * @typedef {{text: string, run: () => void, danger?: boolean}} Item
 */
import {html, nothing, render} from "lit";
import {label} from "./look.js";

/**
 * @param {string} title "" for none
 * @param {string} detail
 * @param {Item[]} items
 * @returns {Promise<void>} once it's closed, before what was chosen is done
 */
export function showSheet(title, detail, items) {
    const dialog = document.createElement("dialog");
    dialog.className = "sheet";
    dialog.setAttribute("closedby", "any"); // the phone's Back, too
    dialog.setAttribute("aria-label", title || "Menu");
    dialog.tabIndex = -1;
    dialog.autofocus = true; // not its first button
    render(html`
        ${title ? html`<header><div class="title">${title}</div><div class="detail">${detail}</div></header>` : nothing}
        ${items.map(({text, run, danger}) => html`<button class=${danger ? "danger" : ""} @click=${() => {
            dialog.close();
            run();
        }}>${label(text)}</button>`)}
        <button class="cancel" @click=${() => dialog.close()}>Cancel</button>`, dialog);
    // Safari before 26 has no closedby.
    dialog.addEventListener("click", (e) => e.target === dialog && dialog.close());
    document.body.append(dialog);
    dialog.showModal();
    return new Promise((resolve) => dialog.addEventListener("close", () => {
        dialog.remove();
        resolve();
    }));
}
