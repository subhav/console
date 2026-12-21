/**
 * The gutter's icons, which say what a row is, as Chrome's DevTools has
 * them. They're drawn at the size they show at, 10 by 10, and fitted to its
 * pixels: straight lines on whole ones, slanted ones at 45 degrees, with
 * square ends and sharp points. So they're sharp on a screen at 100%, which
 * is where to check a change to them.
 */
import {html, svg} from "lit";

/** @param {import("lit").TemplateResult<2>} shape */
const icon = (shape) => html`<svg viewBox="0 0 10 10" width="10" height="10" aria-hidden="true"
    fill="none" stroke="currentColor" stroke-width="1.5">${shape}</svg>`;

/** Input: a command, or what's typed to one. */
export const inputIcon = icon(svg`<path d="M3 1.5L6.5 5L3 8.5"/>`);
export const outputIcon = icon(svg`<path d="M7 1.5L3.5 5L7 8.5"/>`);
export const stderrIcon = icon(svg`<path d="M2 2l6 6M8 2l-6 6"/>`);
/** A terminal's: typing and output together. */
export const terminalIcon = icon(svg`<path d="M1 1.5L4.5 5L1 8.5"/><path d="M5 8.5h5" stroke-width="1"/>`);
/** Paused: more output waits to be read. */
export const pausedIcon = icon(svg`<path d="M3 2v6M7 2v6" stroke-width="2"/>`);
