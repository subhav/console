/**
 * The gutter's icons, which say what a row is, as Chrome's DevTools has
 * them. They're drawn at the size they show at, 10 by 10, and fitted to its
 * pixels: straight lines on whole ones, slanted ones at 45 degrees through
 * the middle of them (between two, both would be solid, and the line heavy),
 * with square ends and sharp points. So they're sharp on a screen at 100%,
 * which is where to check a change to them. The text's baseline is at 9.
 */
import {html, svg} from "lit";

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

/**
 * The window's icons, in the manner of the platform's (Fluent's): drawn at
 * 16 by 16, in lines a pixel wide, whose straight ones are on whole pixels.
 * @param {import("lit").TemplateResult<2>} shape
 */
const toolIcon = (shape) => html`<svg class="icon" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"
    fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round">${shape}</svg>`;

export const backIcon = toolIcon(svg`<path d="M13.5 8.5h-11M7 4L2.5 8.5L7 13"/>`);
export const forwardIcon = toolIcon(svg`<path d="M2.5 8.5h11M9 4L13.5 8.5L9 13"/>`);
export const homeIcon = toolIcon(svg`<path d="M2.5 7L8 2.2L13.5 7V13a.5.5 0 0 1-.5.5H10.5V9.5h-5V13.5H3a.5.5 0 0 1-.5-.5z"/>`);
export const moreIcon = toolIcon(svg`<g fill="currentColor" stroke="none"><circle cx="3" cy="8" r="1.1"/><circle cx="8" cy="8" r="1.1"/><circle cx="13" cy="8" r="1.1"/></g>`);
export const plusIcon = toolIcon(svg`<path d="M8.5 3v11M3 8.5h11"/>`);
export const closeIcon = toolIcon(svg`<path d="M4 4l8 8M12 4l-8 8"/>`);
export const chevronIcon = toolIcon(svg`<path d="M4 6.5l4 4l4-4"/>`);
/** A console: a prompt, in a window. */
export const consoleIcon = toolIcon(svg`<rect x="1.5" y="2.5" width="13" height="11" rx="2"/><path d="M4.5 6L7 8.25L4.5 10.5M8.5 10.5h3"/>`);

/** The title bar's, as Windows draws them: 10 by 10. */
const captionIcon = (/** @type {import("lit").TemplateResult<2>} */ shape) => html`<svg viewBox="0 0 10 10" width="10" height="10" aria-hidden="true"
    fill="none" stroke="currentColor">${shape}</svg>`;
export const minimizeIcon = captionIcon(svg`<path d="M0 5.5h10"/>`);
export const maximizeIcon = captionIcon(svg`<rect x=".5" y=".5" width="9" height="9" rx="1"/>`);
export const restoreIcon = captionIcon(svg`<rect x=".5" y="2.5" width="7" height="7" rx="1"/><path d="M2.5 .5H8A1.5 1.5 0 0 1 9.5 2V7.5"/>`);
export const closeWindowIcon = captionIcon(svg`<path d="M0 0l10 10M10 0L0 10"/>`);

const smallIcon = (/** @type {import("lit").TemplateResult<2>} */ shape) => html`<svg class="icon" viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"
    fill="none" stroke="currentColor" stroke-width="1.3">${shape}</svg>`;
/** Version control's: a branch, forking. */
export const vcsIcon = smallIcon(svg`<circle cx="4.5" cy="3.5" r="1.6"/><circle cx="4.5" cy="12.5" r="1.6"/><circle cx="11.5" cy="5" r="1.6"/><path d="M4.5 5.1v5.8M11.5 6.6c0 3-7 2.5-7 4.3"/>`);
/** A place to be: a machine, connected. */
export const hostIcon = smallIcon(svg`<rect x="1.7" y="2.7" width="12.6" height="8.1" rx="1"/><path d="M5 13.8h6M8 10.8v3"/>`);
