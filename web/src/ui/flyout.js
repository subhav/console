/**
 * A small box under a button, for a few things about what the button is of: a
 * form, as markup, which closes as a menu does.
 */
import {render} from "lit";
import {drawControls} from "./controls.js";
import {gone, placeUnder} from "./floats.js";

/**
 * Shows one, till it's closed. What's marked autofocus in it has the focus.
 * @param {HTMLElement} button
 * @param {import("lit").TemplateResult} markup what's in the form
 * @returns {Promise<{chose: string, fields: FormData | null}>} the value of the
 *     button that closed it, "" if none did, and what was in its fields, unless
 *     that was Escape
 */
export async function showFlyout(button, markup) {
    const form = document.createElement("form");
    form.className = "float flyout";
    form.popover = "auto";
    render(markup, form);
    document.body.append(form);
    drawControls(form);
    let chose = "", escaped = false;
    form.addEventListener("submit", (e) => e.preventDefault());
    form.addEventListener("click", (e) => {
        const chosen = /** @type {Element} */ (e.target).closest("button[value]");
        if (!(chosen instanceof HTMLButtonElement)) return;
        chose = chosen.value;
        form.hidePopover();
    });
    form.addEventListener("keydown", (e) => {
        e.stopPropagation(); // the page's keys are for what's under it
        if (e.key === "Escape") escaped = true;
    });
    placeUnder(form, button);
    form.showPopover();
    const fields = await new Promise((/** @type {(fields: FormData) => void} */ closed) => form.addEventListener("beforetoggle", (e) => {
        if (e.target === form && /** @type {ToggleEvent} */ (e).newState === "closed") closed(new FormData(form));
    }));
    void gone(form).then(() => form.remove());
    return {chose, fields: escaped ? null : fields};
}
