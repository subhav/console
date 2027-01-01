/**
 * The gutter's icons, which say what a row is, as Chrome's DevTools has
 * them. They're drawn at the size they show at, 10 by 10, and fitted to its
 * pixels: straight lines on whole ones, slanted ones at 45 degrees through
 * the middle of them (between two, both would be solid, and the line heavy),
 * with square ends and sharp points. So they're sharp on a screen at 100%,
 * which is where to check a change to them. The text's baseline is at 9.
 * With larger text they're as much larger (app.css).
 */
import {html, nothing, svg} from "lit";

/**
 * An icon of the window's own, for its buttons: which one is the style
 * sheets' to say, as each platform has its own (static/window.css).
 * @param {"sessions" | "ports" | "search" | "more" | "new-tab" | "close" | "chevron" | "console" | "agent" | "file" | "output" | "variables" | "host" | "disconnected" | "star" | "starred"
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

/** Stops what's running. */
export const stopIcon = html`<svg viewBox="0 0 16 16" width="11" height="11" aria-hidden="true"><rect x="3" y="3" width="10" height="10" rx="1" fill="currentColor"/></svg>`;

const smallIcon = (/** @type {import("lit").TemplateResult<2>} */ shape) => html`<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"
    fill="none" stroke="currentColor" stroke-width="1.3">${shape}</svg>`;
/** The status bar's, in a browser's tab. */
export const hostIcon = smallIcon(svg`<rect x="1.7" y="2.7" width="12.6" height="8.1" rx="1"/><path d="M5 13.8h6M8 10.8v3"/>`);
/** One whose session was lost. */
export const disconnectedIcon = smallIcon(svg`<path d="M4.8 2.7h8.5a1 1 0 0 1 1 1v6.1a1 1 0 0 1-.9 1M8.6 10.8H2.7a1 1 0 0 1-1-1V4.4M5 13.8h6M8 10.8v3M1.5 1.5l13 13"/>`);

const shapes = {
    // A branch, forking.
    vcs: svg`<circle cx="3.5" cy="2.5" r="2"/><circle cx="3.5" cy="11.5" r="2"/><circle cx="9.5" cy="3.5" r="2"/><path stroke-linecap="butt" d="M3.5 4.5v5M9.5 5.5a2 2 0 0 1-2 2h-2a2 2 0 0 0-2 2"/>`,
    // Its logo's two snakes, solid.
    python: svg`<g fill="currentColor" fill-rule="evenodd" stroke="none"><path d="M3 3V2a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v2.2A1.8 1.8 0 0 1 8.2 6H4.6A2.6 2.6 0 0 0 2 8.6V10h-.2A1.8 1.8 0 0 1 0 8.2V5.8A1.8 1.8 0 0 1 1.8 4H7V3zM5 1v1h1V1z"/><path transform="rotate(180 6.5 6.5)" d="M3 3V2a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v2.2A1.8 1.8 0 0 1 8.2 6H4.6A2.6 2.6 0 0 0 2 8.6V10h-.2A1.8 1.8 0 0 1 0 8.2V5.8A1.8 1.8 0 0 1 1.8 4H7V3zM5 1v1h1V1z"/></g>`,
    // Its logo's six lambdas.
    nix: svg`<path stroke-linecap="butt" d="M1.82 3.88L7.79 3.88M4.84 3.88L3.49 1.54M7.11 0.95L10.1 6.13M8.62 3.57L9.97 1.23M12.29 4.07L9.3 9.24M10.78 6.69L13.48 6.69M12.18 10.12L6.21 10.12M9.16 10.12L10.51 12.46M6.89 13.05L3.9 7.87M5.38 10.43L4.03 12.77M1.71 9.93L4.7 4.76M3.22 7.31L0.52 7.31"/>`,
    // A box.
    // A shield: what an agent may do.
    shield: svg`<path d="M6.5 1L11.5 2.8v3.7c0 3-2 5-5 6.3c-3-1.3-5-3.3-5-6.3V2.8z"/>`,
    container: svg`<path d="M6.5 1.2L11.5 4v6l-5 2.8L1.5 10V4zM1.5 4l5 2.8 5-2.8M6.5 6.8v6"/>`,
};
/**
 * What a part of the shell's state is of. No platform has icons for these, so
 * they're the same on all, with lines as thick as those of the platform's own
 * (--icon-line). They're drawn at the size they show at, 14 by 14, and fitted
 * to its pixels, as the gutter's are.
 * @param {{icon?: keyof typeof shapes}} shown
 */
export const stateIcon = ({icon}) => icon && shapes[icon] ? html`<svg class="state-icon" viewBox="0 0 14 14" width="14" height="14" aria-hidden="true">${shapes[icon]}</svg>` : nothing;
