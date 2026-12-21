/**
 * The icons, all in one style: a thin line with round ends, as Windows' and
 * the Mac's own are, in the color of the text around it. Drawn, not
 * characters, which each font has in its own size and weight, or as an
 * emoji.
 */
import {html, svg} from "lit";

/**
 * An icon of lines, on a 16 by 16 grid.
 * @param {import("lit").TemplateResult<2>} lines
 * @param {number} [size] in pixels
 */
function icon(lines, size = 13) {
    return html`<svg viewBox="0 0 16 16" width=${size} height=${size} aria-hidden="true"
        fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round">${lines}</svg>`;
}

// In the gutter: what a row is.

/** Input: a command, or what's typed to one. */
export const inputIcon = icon(svg`<path d="M6 4.5L9.5 8 6 11.5"/>`);
/** Output. */
export const outputIcon = icon(svg`<path d="M10 4.5L6.5 8 10 11.5"/>`);
/** What's written to stderr. */
export const stderrIcon = icon(svg`<path d="M4.8 4.8l6.4 6.4M11.2 4.8l-6.4 6.4"/>`);
/** A terminal's: typing and output together. */
export const terminalIcon = icon(svg`<path d="M3 4.5L6.5 8 3 11.5M8.5 12h5"/>`);
/** Paused: more output waits to be read. */
export const pausedIcon = icon(svg`<path d="M6 4.5v7M10 4.5v7"/>`);

// On a command's input, and on buttons.

export const okIcon = icon(svg`<path d="M3.5 8.5l3 3 6-7"/>`);
export const copyIcon = icon(svg`<rect x="5.5" y="5.5" width="8" height="8" rx="1"/><path d="M10.5 3.5v-1a1 1 0 0 0-1-1h-6a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h1"/>`);
export const stopIcon = icon(svg`<rect x="3" y="3" width="10" height="10" rx="1" fill="currentColor" stroke="none"/>`, 11);
export const upIcon = icon(svg`<path d="M8 12.5v-9M4 7.5l4-4 4 4"/>`);
export const downIcon = icon(svg`<path d="M8 3.5v9M4 8.5l4 4 4-4"/>`);
export const closeIcon = icon(svg`<path d="M4 4l8 8M12 4l-8 8"/>`);

// In the status bar.

/** Version control's: a branch, forking. */
export const vcsIcon = icon(svg`<circle cx="4.5" cy="3.5" r="1.6"/><circle cx="4.5" cy="12.5" r="1.6"/><circle cx="11.5" cy="5" r="1.6"/><path d="M4.5 5.1v5.8M11.5 6.6c0 3-7 2.5-7 4.3"/>`, 12);
/** A place to be: a machine, connected. */
export const hostIcon = icon(svg`<rect x="1.7" y="2.7" width="12.6" height="8.1" rx="1"/><path d="M5 13.8h6M8 10.8v3"/>`, 12);
