/**
 * Icons for a Mac, drawn in the manner of its own, SF Symbols, whose names
 * they have here: Apple's license keeps those to what the system draws.
 */
import {html, svg} from "lit";

/** @param {import("lit").TemplateResult<2>} shape @param {number} [size] */
const icon = (shape, size = 16) => html`<svg class="icon" viewBox="0 0 16 16" width=${size} height=${size} aria-hidden="true"
    fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${shape}</svg>`;

/** A window with a panel at a side of it. @param {string} line */
const panel = (line) => icon(svg`<rect x="1.25" y="2.75" width="13.5" height="10.5" rx="2.25" stroke-width="1.3"/><path stroke-width="1.3" d=${line}/>`);

/** @type {import("../platform.js").Platform["icons"]} */
export const icons = {
    back: icon(svg`<path d="M10 3L5 8l5 5"/>`), // chevron.left
    forward: icon(svg`<path d="M6 3l5 5l-5 5"/>`), // chevron.right
    home: icon(svg`<path stroke-width="1.3" d="M1.5 8L8 2.3L14.5 8M3.5 6.6V12.6a1 1 0 0 0 1 1h7a1 1 0 0 0 1-1V6.6M6.5 13.4V9.6h3v3.8"/>`), // house
    more: icon(svg`<g fill="currentColor" stroke="none"><circle cx="3" cy="8" r="1.35"/><circle cx="8" cy="8" r="1.35"/><circle cx="13" cy="8" r="1.35"/></g>`), // ellipsis
    newTab: icon(svg`<path d="M8 2.5v11M2.5 8h11"/>`), // plus
    close: icon(svg`<path stroke-width="1.8" d="M4 4l8 8M12 4l-8 8"/>`, 12), // xmark
    chevron: icon(svg`<path stroke-width="2" d="M4 6.2l4 4l4-4"/>`, 12), // chevron.down
    console: icon(svg`<rect x="1.25" y="2.25" width="13.5" height="11.5" rx="2.25" stroke-width="1.3"/><path stroke-width="1.3" d="M4.3 5.6L6.5 7.4L4.3 9.2M7.8 9.6h3"/>`), // apple.terminal
    host: icon(svg`<rect x="1.25" y="2" width="13.5" height="9" rx="1.5" stroke-width="1.3"/><path stroke-width="1.3" d="M5.5 14h5M8 11v3"/>`), // desktopcomputer
    vcs: icon(svg`<g stroke-width="1.5"><circle cx="4.5" cy="3.4" r="1.7"/><circle cx="4.5" cy="12.6" r="1.7"/><circle cx="11.5" cy="5" r="1.7"/><path d="M4.5 5.1v5.8M11.5 6.7c0 3-7 2.4-7 4.2"/></g>`, 13), // arrow.triangle.branch
    // The title bar's are the system's.
    minimize: html``, maximize: html``, restore: html``, closeWindow: html``,
    dockLeft: panel("M6 3v10"), // sidebar.left
    dockRight: panel("M10 3v10"), // sidebar.right
    dockBottom: panel("M1.5 9.5h13"), // rectangle.bottomthird.inset.filled
    check: icon(svg`<path stroke-width="1.8" d="M3 8.5l3.2 3.5L13 4"/>`, 12), // checkmark
};
