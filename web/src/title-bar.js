/**
 * What makes the bar at the window's top its title bar, where the page draws
 * that: its buttons, and moving the window by it. Which bar that is, is the
 * platform's style sheet's to say, so both have the buttons. On Windows, WebView2 moves
 * it (app-region: drag, in windows.css).
 */
import {html, nothing} from "lit";
import {symbol} from "./icons.js";
import {keepFocus} from "./toast.js";

/** @typedef {import("./window.js").Frame} Frame */

/** How far the pointer moves, in px, before it moves the window. */
const DRAG = 4;

/** The buttons, as GNOME's setting has them, but for those the user has moved: at the right of the colon, the right. */
const BUTTONS = ":minimize,maximize,close";

/**
 * The buttons at an end of the title bar.
 * @param {Frame | undefined} frame
 * @param {"left" | "right"} end
 */
export function windowButtons(frame, end) {
    if (!frame) return nothing;
    const {maximized} = frame.state;
    const all = {
        minimize: {name: "Minimize", icon: symbol("minimize"), run: frame.minimize},
        maximize: {name: maximized ? "Restore" : "Maximize", icon: symbol(maximized ? "restore" : "maximize"), run: frame.maximize},
        close: {name: "Close", icon: symbol("close-window"), run: frame.close},
    };
    const shown = ((frame.state.buttons || BUTTONS).split(":")[end === "left" ? 0 : 1] ?? "").split(",")
        .filter((b) => b in all).map((b) => /** @type {keyof typeof all} */ (b));
    return shown.length ? html`<div class="window-buttons ${end}" @mousedown=${keepFocus}>${shown.map((b) => html`<button type="button" tabindex="-1"
        class=${b} title=${all[b].name} aria-label=${all[b].name} @click=${() => all[b].run()}>${all[b].icon}</button>`)}</div>` : nothing;
}

/**
 * Has a bar move the window, where the page asks for that: dragged, even by
 * a button, as GTK's title bars are; and double-clicked where there's none,
 * it maximizes it.
 * @param {HTMLElement} bar
 * @param {Frame | undefined} frame
 */
export function moveBy(bar, frame) {
    const {drag, maximize} = frame ?? {};
    if (!drag || !maximize) return;
    const on = (/** @type {Event} */ e, /** @type {string} */ what) => /** @type {Element} */ (e.target).closest(what);
    /** @type {{x: number, y: number} | null} */
    let from = null;
    let dragged = false;
    bar.addEventListener("mousedown", (e) => {
        dragged = false;
        if (e.button !== 0 || on(e, "input, [role=listbox]")) return;
        e.preventDefault(); // the focus stays
        from = {x: e.clientX, y: e.clientY};
    });
    addEventListener("mousemove", (e) => {
        if (!from || Math.hypot(e.clientX - from.x, e.clientY - from.y) < DRAG) return;
        from = null;
        if (!(e.buttons & 1)) return;
        dragged = true;
        drag(); // the system has the pointer from here
    });
    addEventListener("mouseup", () => (from = null));
    // Letting go of the window isn't clicking the button.
    bar.addEventListener("click", (e) => {
        if (!dragged) return;
        e.stopPropagation();
        e.preventDefault();
    }, true);
    bar.addEventListener("dblclick", (e) => on(e, "button, input, [role=listbox]") || maximize());
}
