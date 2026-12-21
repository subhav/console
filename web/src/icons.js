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
    fill="none" stroke="currentColor" stroke-width="1.25">${shape}</svg>`;

/** Input: a command, or what's typed to one. */
export const inputIcon = icon(svg`<path d="M3.5 1.5L7 5L3.5 8.5"/>`);
export const outputIcon = icon(svg`<path d="M6.5 1.5L3 5L6.5 8.5"/>`);
export const stderrIcon = icon(svg`<path d="M2 2l6 6M8 2l-6 6"/>`);
/** A terminal's: typing and output together. A box, on the baseline. */
export const terminalIcon = icon(svg`<path fill="currentColor" stroke="none" fill-rule="evenodd" d="M0 7V2C0 .9.9 0 2 0h6c1.1 0 2 .9 2 2v5c0 1.1-.9 2-2 2H2C.9 9 0 8.1 0 7zM1.47 3.03L2.94 4.5 1.47 5.97l1.06 1.06L5.06 4.5 2.53 1.97zM5.5 7.25h3v-1.5h-3z"/>`);
/** Paused: more output waits to be read. */
export const pausedIcon = icon(svg`<path d="M3 2v6M7 2v6" stroke-width="2"/>`);
