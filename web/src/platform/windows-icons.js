/**
 * Windows' own icons: the font its apps have them from, Segoe Fluent Icons,
 * or on Windows 10, Segoe MDL2 Assets, which has the same ones at the same
 * places. (See static/platform/windows.css. The font comes with Windows, and
 * can't come with the console.) They're listed at
 * https://learn.microsoft.com/windows/apps/design/style/segoe-fluent-icons-font
 */
import {html} from "lit";

/** @param {string} glyph @param {string} [kind] for its size */
const icon = (glyph, kind = "") => html`<span class="icon glyph ${kind}" aria-hidden="true">${glyph}</span>`;

/** @type {import("../platform.js").Platform["icons"]} */
export const icons = {
    back: icon("\uE72B"), // Back
    forward: icon("\uE72A"), // Forward
    home: icon("\uE80F"), // Home
    more: icon("\uE712"), // More
    newTab: icon("\uE710", "small"), // Add
    close: icon("\uE711", "small"), // Cancel
    chevron: icon("\uE70D", "small"), // ChevronDown
    console: icon("\uE756"), // CommandPrompt
    host: icon("\uE7F4"), // TVMonitor
    vcs: icon("\uEA3C", "small"), // MergeCall
    minimize: icon("\uE921", "caption"), // ChromeMinimize
    maximize: icon("\uE922", "caption"), // ChromeMaximize
    restore: icon("\uE923", "caption"), // ChromeRestore
    closeWindow: icon("\uE8BB", "caption"), // ChromeClose
    dockLeft: icon("\uE90C"), // DockLeft
    dockRight: icon("\uE90D"), // DockRight
    dockBottom: icon("\uE90E"), // DockBottom
    check: icon("\uE73E", "small"), // CheckMark
};
