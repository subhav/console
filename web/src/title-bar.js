/**
 * What makes the bar at the window's top its title bar, where the page draws
 * that: its buttons, and moving the window by it. Which bar that is, is the
 * platform's style sheet's to say, so both have the buttons. On Windows, WebView2 moves
 * it (app-region: drag, in windows.css), or Windows itself (see tellPlaces).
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
        class=${b === "maximize" ? `${b} ${frame.state.maximizeButton ?? ""}` : b} title=${all[b].name} aria-label=${all[b].name} @click=${() => all[b].run()}>${all[b].icon}</button>`)}</div>` : nothing;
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
        if (dragged) e.stopPropagation();
        if (dragged) e.preventDefault();
    }, true);
    bar.addEventListener("dblclick", (e) => on(e, "button, input, [role=listbox]") || maximize());
}

/** How much of the top of a window that's not maximized is its edge, to size it by. */
const EDGE = 4;

/**
 * Tells the window where the title bar's parts are, as they move, if it asks
 * to know.
 * @param {HTMLElement} bar that has them, drawn
 * @param {Frame} frame
 */
export function tellPlaces(bar, frame) {
    const {titleBar} = frame;
    if (!titleBar) return;
    let told = "";
    const tell = () => {
        // What the app has there would be over an open menu, too, and a
        // click there wouldn't close it.
        const open = document.querySelector(":popover-open");
        /** @param {string} part */
        const place = (part) => {
            const el = bar.querySelector(part);
            if (!el || open || frame.state.fullscreen) return [0, 0, 0, 0];
            const {left, top, right, bottom} = el.getBoundingClientRect();
            const edge = frame.state.maximized ? 0 : EDGE;
            const [l, t, r, b] = [left, Math.max(top, edge), right, bottom].map((n) => Math.round(n * devicePixelRatio));
            return [l, t, r - l, Math.max(0, b - t)];
        };
        const parts = {caption: place(".rest"), maximize: place(".maximize")};
        if (JSON.stringify(parts) === told) return;
        told = JSON.stringify(parts);
        titleBar(parts);
    };
    // The buttons keep their size, so they move only as the bar changes its.
    const sizes = new ResizeObserver(tell);
    for (const el of [bar, bar.querySelector(".rest")]) if (el) sizes.observe(el);
    addEventListener("resize", tell); // zoomed, or on another screen
    document.addEventListener("toggle", tell, true);
}
