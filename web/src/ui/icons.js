/** The icons of buttons, tabs and lists, which each platform has its own of. */
import {html} from "lit";

/**
 * An icon of the window's own, for its buttons: which one is the style
 * sheets' to say, as each platform has its own (static/window.css).
 * @param {"sessions" | "ports" | "search" | "more" | "new-tab" | "close" | "chevron" | "console" | "agent" | "file" | "output" | "variables" | "host" | "disconnected" | "star" | "starred"
 *     | "minimize" | "maximize" | "restore" | "close-window" | "dock-left" | "dock-right" | "dock-bottom"} name
 */
export const symbol = (name) => html`<span class="symbol symbol-${name}" aria-hidden="true"></span>`;

/** Busy: a ring that turns, the size of a symbol. */
export const ring = html`<svg class="ring" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="8" cy="8" r="6.5"/></svg>`;
