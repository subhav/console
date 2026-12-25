/**
 * What makes the bar at the window's top its title bar, where the page draws
 * that: its buttons, and moving the window by it. Which bar that is, is the
 * platform's style sheet's to say, so both have the buttons.
 */
import {html, nothing} from "lit";
import {keepFocus} from "./buttons.js";
import {symbol} from "./icons.js";

/** @typedef {import("./window.js").Frame} Frame */

/** How far the pointer moves, in px, before it moves the window. */
const DRAG = 4;

/** The buttons, unless the user has them otherwise, as GNOME's setting has them: those before the colon are on the left. */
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
 * Has the page move the window by its title bar: dragged; and say when it's
 * clicked where there's nothing else, for what the platform has that do. What's
 * the title bar is the style sheets' to say, with --grip: move, as app-region:
 * drag would. WebKit hasn't that; and for WebView2's, see window.md.
 * @param {Frame} frame
 */
export function moveByTitleBar({drag, titleClick}) {
    const grips = (/** @type {Event} */ e) => getComputedStyle(/** @type {Element} */ (e.target)).getPropertyValue("--grip") === "move";
    const bare = (/** @type {Event} */ e) => grips(e) && !/** @type {Element} */ (e.target).closest("button, .tab");
    /** @type {{x: number, y: number} | null} */
    let from = null;
    let dragged = false;
    addEventListener("mousedown", (e) => {
        dragged = false;
        if (e.button !== 0 || !grips(e)) return;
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
    addEventListener("click", (e) => {
        if (!dragged) return;
        dragged = false;
        e.stopPropagation();
        e.preventDefault();
    }, true);
    addEventListener("dblclick", (e) => bare(e) && titleClick("double"));
    addEventListener("auxclick", (e) => bare(e) && titleClick(e.button === 1 ? "middle" : "right"));
}
