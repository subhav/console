/**
 * The platform the app's window looks and acts as one of. How it looks is a
 * style sheet's (static/platform/), which has everything a platform is known
 * by: its colors, sizes and shapes. Here is what a style sheet can't say.
 *
 * @typedef {"back" | "forward" | "home" | "more" | "newTab" | "close" | "chevron" | "console" | "host" | "vcs"
 *     | "minimize" | "maximize" | "restore" | "closeWindow" | "dockLeft" | "dockRight" | "dockBottom" | "check"} IconName
 *
 * @typedef {object} Platform
 * @property {"windows" | "gnome" | "mac"} name its style sheet's, and a class of the page's root
 * @property {boolean} tabsOnTop whether the tabs are in the title bar, over
 *     the bar, as in Windows' apps; or under it, with the bar in the title
 *     bar, and hidden while there's one, as in GNOME's and the Mac's
 * @property {boolean} menuArrow whether a button's menu points at it
 * @property {boolean} titleCase whether menus Say Things Like This
 * @property {string} buttons the title bar's buttons, as GNOME's setting has
 *     them: those left of the colon are at the left. "" if the system draws them.
 * @property {Record<IconName, import("lit").TemplateResult>} icons
 */
import {icons as gnome} from "./platform/gnome-icons.js";
import {icons as mac} from "./platform/mac-icons.js";
import {icons as windows} from "./platform/windows-icons.js";
import {MAC} from "./keys.js";

/** @type {Record<Platform["name"], Platform>} */
const PLATFORMS = {
    windows: {name: "windows", tabsOnTop: true, menuArrow: false, titleCase: false, buttons: ":minimize,maximize,close", icons: windows},
    gnome: {name: "gnome", tabsOnTop: false, menuArrow: true, titleCase: true, buttons: ":minimize,maximize,close", icons: gnome},
    mac: {name: "mac", tabsOnTop: false, menuArrow: false, titleCase: true, buttons: "", icons: mac},
};

/**
 * The one the user is on: Linux's desktops, and any other, get GNOME's. To
 * see another, add &platform=mac, say, to the page's address as it opens.
 * @returns {Platform}
 */
function current() {
    if (typeof location === "undefined") return PLATFORMS.gnome; // under test
    const asked = new URLSearchParams(location.hash.slice(1)).get("platform");
    if (asked) sessionStorage.setItem("platform", asked);
    const name = sessionStorage.getItem("platform") ?? (MAC ? "mac" : /Win/.test(navigator.platform) ? "windows" : "gnome");
    return PLATFORMS[/** @type {Platform["name"]} */ (name)] ?? PLATFORMS.gnome;
}

export const platform = current();
export const {icons} = platform;

/** Words that stay as they are in a title, unless first. */
const SMALL = new Set(["a", "an", "and", "as", "at", "by", "for", "from", "in", "of", "on", "or", "the", "this", "to", "with"]);

/**
 * What a menu's item says, as the platform's do: "New Tab" or "New tab".
 * @param {string} text as Windows has it
 */
export function menuText(text) {
    return platform.titleCase ? titleCase(text) : text;
}

/** @param {string} text */
export function titleCase(text) {
    return text.replace(/\S+/g, (word, at) => at && SMALL.has(word) ? word : word[0].toUpperCase() + word.slice(1));
}

/**
 * What a button's tooltip says: its name, and a key that does the same.
 * @param {string} name
 * @param {string} [key] from keyFor
 */
export function tip(name, key) {
    return key ? `${menuText(name)} (${key})` : menuText(name);
}
