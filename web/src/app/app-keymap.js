/**
 * The keys of the app's pages and its settings; with a console's (keymap.js), all
 * there are, which notes/keyboard.md shows (npm run keymap writes the doc's
 * tables; a test checks they're current), and what a menu or a button says of an
 * action's key.
 *
 * @typedef {import("../ui/keys.js").Entry} Entry
 */
import {CONTEXTS as CONSOLE_CONTEXTS, KEYMAP as CONSOLE_KEYS} from "../console/keymap.js";
import {MAC, keysFor, menuKey} from "../ui/keys.js";

/** @satisfies {Record<string, Entry[]>} */
export const APP_KEYS = {
    page: [
        {keys: ["Ctrl-,"], mac: ["Mod-,"], action: "settings", does: "Settings"},
        {keys: ["Ctrl-Shift-?"], mac: ["Mod-Shift-?"], action: "keys", does: "Keyboard shortcuts: the most useful of these; again, close them"},
    ],
    window: [
        {keys: ["Ctrl-t", "Ctrl-Shift-t"], mac: ["Mod-t"], action: "newTab", does: "New tab: a new shell on the same machine, in the same folder"},
        {keys: ["Ctrl-w", "Ctrl-Shift-w", "Ctrl-F4"], mac: ["Mod-w"], action: "closeTab", does: "Close the tab; the last one, with its window"},
        {keys: ["Ctrl-Tab", "Ctrl-PageDown", "Ctrl-Shift-PageDown"], mac: ["Ctrl-Tab", "Mod-Shift-}"], action: "nextTab", does: "Next tab"},
        {keys: ["Ctrl-Shift-Tab", "Ctrl-PageUp", "Ctrl-Shift-PageUp"], mac: ["Ctrl-Shift-Tab", "Mod-Shift-{"], action: "previousTab", does: "Previous tab"},
        {keys: ["Ctrl-=", "Ctrl-+", "Ctrl-Shift-+"], mac: ["Mod-=", "Mod-+", "Mod-Shift-+"], action: "largerText", does: "Larger text, in the consoles"},
        {keys: ["Ctrl--"], mac: ["Mod--"], action: "smallerText", does: "Smaller text"},
        {keys: ["Ctrl-0"], mac: ["Mod-0"], action: "usualText", does: "The usual size of text"},
        {keys: ["Ctrl-Shift-l", "Alt-d"], mac: ["Mod-l"], action: "address", does: "Edit the address: the folder to go to, or a host"},
        // After those for text: where Shift-1 types a "+", it's larger text.
        {
            keys: ["1", "2", "3", "4", "5", "6", "7", "8"].flatMap((n) => [`Ctrl-${n}`, `Ctrl-Shift-${n}`]),
            mac: ["1", "2", "3", "4", "5", "6", "7", "8"].map((n) => `Mod-${n}`),
            action: "goToTab",
            does: "The tab at that place",
        },
        {keys: ["Ctrl-9", "Ctrl-Shift-9"], mac: ["Mod-9"], action: "lastTab", does: "The last tab"},
    ],
    settings: [
        {keys: ["Ctrl-w", "Escape"], mac: ["Mod-w", "Escape"], action: "close", does: "Close it"},
    ],
};

/** @typedef {import("../console/keymap.js").Context | keyof typeof APP_KEYS} Context */

/** @type {Record<Context, string>} */
export const CONTEXTS = {
    ...CONSOLE_CONTEXTS,
    page: "Everywhere but in VS Code",
    window: "Everywhere in the app's window, which has tabs",
    settings: "In the settings' window",
};

/** All of them. @type {Record<Context, Entry[]>} */
export const KEYMAP = {...CONSOLE_KEYS, ...APP_KEYS};

/**
 * What the cheat sheet (cheat-sheet.js) has: what's worth knowing and wouldn't
 * be guessed, or seen in a menu; not what any editor does. In each group, a
 * row's name, and the actions whose keys it shows.
 * @type {{title: string, rows: [name: string, ...actions: string[]][], tabs?: boolean}[]}
 *     tabs: whether it's only for a window with tabs, which a browser's has of its own
 */
export const CHEAT_SHEET = [
    {title: "Prompt", rows: [
        ["New line", "newline"],
        ["Accept suggestion", "acceptSuggestion"],
        ["Accept a word of it", "acceptSuggestionWord"],
        ["Search history", "searchHistory"],
        ["Previous, next folder", "previousDir", "nextDir"],
    ]},
    {title: "Running command", rows: [
        ["Interrupt", "interrupt"],
        ["Stop", "stop"],
        ["Suspend", "suspend"],
        ["End of input", "eof"],
    ]},
    {title: "Selected command", rows: [
        ["Select previous, next", "previousCommand", "nextCommand"],
        ["Fold, unfold", "fold", "unfold"],
        ["Fold, unfold all", "foldAll", "unfoldAll"],
        ["Top, bottom of output", "top", "bottom"],
        ["Back to prompt", "backToPrompt"],
    ]},
    {title: "Window", tabs: true, rows: [
        ["Go to folder", "address"],
        ["Command palette", "palette"],
        ["Keyboard shortcuts", "keys"],
    ]},
];

/**
 * An action's key on this platform, the first if it has several (or several
 * contexts have it); "" if it has none.
 * @param {string} action
 * @param {boolean} [mac]
 */
export function firstKey(action, mac = MAC) {
    const entry = Object.values(KEYMAP).flat().find((e) => e.action === action);
    return (entry && keysFor(entry, mac)[0]) ?? "";
}

/**
 * The same, as the platform's menus have it.
 * @param {string} action
 */
export function keyFor(action) {
    return menuKey(firstKey(action));
}
