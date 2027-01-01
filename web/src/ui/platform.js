/**
 * The platform the app's window looks and acts as one of. All of how it
 * looks, and where things are, is its style sheet's (static/platform/),
 * under a class of the page's root of its name. Here is what a style sheet
 * can't do: words, which are also in tooltips, and in menus of the system's.
 */
import {MAC} from "./keys.js";

/**
 * The one the user is on: Linux's desktops, and any other, get GNOME's. To
 * see another, add &platform=mac, say, to the page's address as it opens.
 * @returns {"windows" | "gnome" | "mac"}
 */
function current() {
    if (typeof location === "undefined") return "gnome"; // under test
    const asked = new URLSearchParams(location.hash.slice(1)).get("platform");
    if (asked) sessionStorage.setItem("platform", asked);
    const name = sessionStorage.getItem("platform") ?? (MAC ? "mac" : /Win/.test(navigator.platform) ? "windows" : "gnome");
    return name === "windows" || name === "mac" ? name : "gnome";
}

export const platform = current();

/**
 * How the platforms differ in what a style sheet can't do. Code checks one of these,
 * and not which platform it's on.
 */
const CONVENTIONS = {
    windows: {
        /** Whether menus and tooltips are in title case. */
        titleCase: false,
        /** Whether a window with one tab shows the tab bar, unless the user has set that. */
        tabBarForOne: true,
        /** Whether the button for a new tab is at the end of the bar, with the tools. */
        newTabAtEnd: false,
        /** Whether a dialog's main button goes before Cancel. */
        actionFirst: true,
        /** Whether Enter presses Cancel in a warning. If not, it does nothing. */
        enterCancels: true,
        /** Whether we draw a drop-down's list. If not, the browser shows the system's. */
        drawnDropDowns: true,
        /** Whether right-clicking selected text shows the browser's menu, not ours. */
        browserTextMenu: false,
        /** Whether a solid title bar may be tinted with the accent color. */
        accentTitleBar: true,
        /** Whether other apps show colors as they are, on a screen that shows more than sRGB, where a web view converts them. */
        colorsAsTheyAre: true,
    },
    gnome: {titleCase: true, tabBarForOne: false, newTabAtEnd: false, actionFirst: false, enterCancels: true, drawnDropDowns: true, browserTextMenu: false, accentTitleBar: false, colorsAsTheyAre: false},
    mac: {titleCase: true, tabBarForOne: false, newTabAtEnd: true, actionFirst: false, enterCancels: false, drawnDropDowns: false, browserTextMenu: true, accentTitleBar: false, colorsAsTheyAre: false},
};

export const conventions = CONVENTIONS[platform];

/** Words that stay as they are in a title, unless first; and shells' names. */
const SMALL = new Set(["a", "an", "and", "as", "at", "by", "for", "from", "in", "of", "on", "or", "the", "this", "to", "with", "bash", "zsh", "fish", "osh", "ysh"]);

/**
 * What a menu's item says, as the platform's do: Windows' "New tab", and
 * others' "New Tab".
 * @param {string} text as Windows has it
 */
export function menuText(text) {
    return conventions.titleCase ? titleCase(text) : text;
}

/** Not what's quoted: that's someone's own words. @param {string} text */
export function titleCase(text) {
    return text.replace(/“[^”]*”|\S+/g, (word, at) => at && SMALL.has(word) || word[0] === "“" ? word : word[0].toUpperCase() + word.slice(1));
}

/**
 * What a button's tooltip says: its name, and a key that does the same.
 * @param {string} name
 * @param {string} [key] from keyFor
 */
export function tip(name, key) {
    return key ? `${menuText(name)} (${key})` : menuText(name);
}
