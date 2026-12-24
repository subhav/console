/**
 * The gutter's icons, which say what a row is, as Chrome's DevTools has
 * them. They're drawn at the size they show at, 10 by 10, and fitted to its
 * pixels: straight lines on whole ones, slanted ones at 45 degrees through
 * the middle of them (between two, both would be solid, and the line heavy),
 * with square ends and sharp points. So they're sharp on a screen at 100%,
 * which is where to check a change to them. The text's baseline is at 9.
 * With larger text they're as much larger (app.css).
 */
import {html, svg} from "lit";

/**
 * An icon of the window's own, for its buttons: which one is the style
 * sheets' to say, as each platform has its own (static/window.css).
 * @param {"sessions" | "ports" | "search" | "more" | "new-tab" | "close" | "chevron" | "console" | "host" | "disconnected" | "vcs"
 *     | "minimize" | "maximize" | "restore" | "close-window" | "dock-left" | "dock-right" | "dock-bottom"} name
 */
export const symbol = (name) => html`<span class="symbol symbol-${name}" aria-hidden="true"></span>`;

/** Busy: a ring that turns, the size of a symbol. */
export const ring = html`<svg class="ring" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="8" cy="8" r="6.5"/></svg>`;

/** @param {import("lit").TemplateResult<2>} shape */
const icon = (shape) => html`<svg viewBox="0 0 10 10" width="10" height="10" aria-hidden="true"
    fill="none" stroke="currentColor" stroke-width="1.5">${shape}</svg>`;

/** Input: a command, or what's typed to one. */
export const inputIcon = icon(svg`<path d="M3.5 1.5L7 5L3.5 8.5"/>`);
export const outputIcon = icon(svg`<path d="M6.5 1.5L3 5L6.5 8.5"/>`);
export const stderrIcon = icon(svg`<path d="M2 2l6 6M8 2l-6 6"/>`);
/** A terminal's: typing and output together. A box, on the baseline. */
export const terminalIcon = icon(svg`<path fill="currentColor" stroke="none" fill-rule="evenodd" d="M0 7V2C0 .9.9 0 2 0h6c1.1 0 2 .9 2 2v5c0 1.1-.9 2-2 2H2C.9 9 0 8.1 0 7zM1.47 3.03L2.94 4.5 1.47 5.97l1.06 1.06L5.06 4.5 2.53 1.97zM5.5 7.25h3v-1.5h-3z"/>`);
/** Paused: more output waits to be read. */
export const pausedIcon = icon(svg`<path d="M3 2v6M7 2v6" stroke-width="2"/>`);

const smallIcon = (/** @type {import("lit").TemplateResult<2>} */ shape) => html`<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"
    fill="none" stroke="currentColor" stroke-width="1.3">${shape}</svg>`;
/** The status bar's, in a browser's tab. Version control's: a branch, forking. */
export const vcsIcon = smallIcon(svg`<circle cx="4.5" cy="3.5" r="1.6"/><circle cx="4.5" cy="12.5" r="1.6"/><circle cx="11.5" cy="5" r="1.6"/><path d="M4.5 5.1v5.8M11.5 6.6c0 3-7 2.5-7 4.3"/>`);
/** A machine. */
export const hostIcon = smallIcon(svg`<rect x="1.7" y="2.7" width="12.6" height="8.1" rx="1"/><path d="M5 13.8h6M8 10.8v3"/>`);
/** One whose session was lost. */
export const disconnectedIcon = smallIcon(svg`<path d="M4.8 2.7h8.5a1 1 0 0 1 1 1v6.1a1 1 0 0 1-.9 1M8.6 10.8H2.7a1 1 0 0 1-1-1V4.4M5 13.8h6M8 10.8v3M1.5 1.5l13 13"/>`);
