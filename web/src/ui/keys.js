/**
 * Matching keys against specs, and running the first binding that matches.
 * Which keys do what is in keymap.js, and app-keymap.js.
 *
 * A key is written like CodeMirror's: modifiers, then the key's name as
 * KeyboardEvent.key gives it, joined by "-": "Ctrl-l", "Shift-ArrowLeft",
 * "Space", "G". "Mod" is Cmd on a Mac and Ctrl elsewhere, as in
 * CodeMirror. A character typed on its own, like "G" or "/", already says
 * whether Shift was down, so Shift isn't checked for it; with Ctrl, Cmd or
 * Alt it is, and the letter's case is ignored: "Ctrl-Shift-c". A digit is the
 * key it's on: "Ctrl-Shift-1", though that types a "!".
 *
 * @typedef {Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey"> & {code?: string}} KeyLike
 * @typedef {{key: string, run: (e: KeyboardEvent) => boolean | void}} Binding
 *     run returns false to let the key through, to the next binding or the
 *     browser.
 */

/** Whether this is a Mac, where app commands use Cmd. */
export const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

/**
 * @param {KeyLike} e
 * @param {string} spec
 * @param {boolean} [mac] which platform's Mod
 */
export function matches(e, spec, mac = MAC) {
    const {parts, named} = parse(spec);
    const name = named === "Space" ? " " : named;
    const mods = new Set(parts);
    if (mods.delete("Mod")) mods.add(mac ? "Meta" : "Ctrl");
    const chord = mods.has("Ctrl") || mods.has("Meta") || mods.has("Alt");
    const key = e.key.length === 1 && chord ? e.key.toLowerCase() : e.key;
    if (key !== name && !(chord && digit(e) === name)) return false;
    if (e.ctrlKey !== mods.has("Ctrl") || e.metaKey !== mods.has("Meta") || e.altKey !== mods.has("Alt")) return false;
    if ((named.length !== 1 || chord) && e.shiftKey !== mods.has("Shift")) return false;
    return true;
}

/**
 * The digit on a key, or "": with Shift, most layouts have it type something else.
 * @param {KeyLike} e
 */
export function digit({key, code = "", shiftKey}) {
    return /^\d$/.test(key) ? key : shiftKey && /^Digit\d$/.test(code) ? code.slice(-1) : "";
}

/**
 * A spec's modifiers and key, which may itself be "-": "Ctrl--".
 * @param {string} spec
 */
export function parse(spec) {
    const at = spec.lastIndexOf("-", spec.length - 2);
    return {parts: at < 0 ? [] : spec.slice(0, at).split("-"), named: spec.slice(at + 1)};
}

const NAMES = /** @type {Record<string, string>} */ ({
    ArrowUp: "↑", ArrowDown: "↓", ArrowLeft: "←", ArrowRight: "→", Escape: "Esc",
});

/**
 * A key as people write it: "Ctrl-Shift-F", "Cmd-↑", "Option-Backspace".
 * @param {string} spec
 * @param {boolean} [mac]
 */
export function show(spec, mac = MAC) {
    const {parts, named: key} = parse(spec);
    const mods = parts.map((m) => (m === "Mod" ? (mac ? "Cmd" : "Ctrl") : m === "Alt" && mac ? "Option" : m));
    const chord = mods.some((m) => m !== "Shift");
    const name = NAMES[key] ?? (chord && key.length === 1 ? key.toUpperCase() : key);
    return [...mods, name].join("-");
}

/** A Mac's signs for its modifiers, in the order it has them. */
const SIGNS = {Ctrl: "⌃", Alt: "⌥", Shift: "⇧", Meta: "⌘"};

/**
 * A key as the platform's menus have it: "Ctrl+Shift+F", or "⇧⌘F". Letters
 * are capitals there, so one that is a capital has Shift with it.
 * @param {string} spec
 * @param {boolean} [mac]
 */
export function menuKey(spec, mac = MAC) {
    const {parts, named: key} = parse(spec);
    if (/^[A-Z]$/.test(spec)) parts.push("Shift");
    const name = NAMES[key] ?? (key.length === 1 ? key.toUpperCase() : key);
    if (!mac) return [...parts.map((m) => (m === "Mod" ? "Ctrl" : m)), name].join("+");
    const mods = parts.map((m) => (m === "Mod" ? "Meta" : m));
    return Object.entries(SIGNS).filter(([m]) => mods.includes(m)).map(([, sign]) => sign).join("") + name;
}

/**
 * A key as the app has it for the system's menus: "CmdOrCtrl+Shift+P",
 * or "Alt+Left".
 * @param {string} spec
 */
export function nativeKey(spec) {
    const {parts, named: key} = parse(spec);
    return [...parts.map((m) => (m === "Mod" ? "CmdOrCtrl" : m)), key.length === 1 ? key.toUpperCase() : key.replace("Arrow", "")].join("+");
}

/**
 * Runs the first binding that matches e and doesn't decline, and stops the
 * browser's own handling of the key. Reports whether one ran.
 * @param {KeyboardEvent} e
 * @param {Binding[]} bindings
 */
export function dispatch(e, bindings) {
    for (const b of bindings) {
        if (matches(e, b.key) && b.run(e) !== false) {
            e.preventDefault();
            e.stopPropagation();
            return true;
        }
    }
    return false;
}

/**
 * What a key does, in a table of them (keymap.js, app-keymap.js). One with an action is bound
 * from there, by bindings(). One without describes what's done elsewhere (the
 * browser, CodeMirror, or another context's action), so the table tells the
 * whole story.
 * @typedef {{
 *     keys: string[],
 *     mac?: string[],
 *     action?: string,
 *     does: string,
 * }} Entry
 *     keys, in the notation above, for Windows and Linux, and for the Mac
 *     too unless mac says otherwise.
 */

/**
 * A table's keys on this platform, bound to their actions.
 * @template {(arg: any) => boolean | void} F a handler: dispatch's, or a CodeMirror command
 * @param {Entry[]} entries
 * @param {Record<string, F>} actions
 *     one for each action the entries name, and no others
 * @param {boolean} [mac]
 * @returns {{key: string, run: F}[]}
 */
export function bindings(entries, actions, mac = MAC) {
    const named = new Set(entries.flatMap((e) => (e.action ? [e.action] : [])));
    for (const a of new Set([...named, ...Object.keys(actions)])) {
        if (!named.has(a) || !actions[a]) throw new Error(`keymap: action ${a} is ${named.has(a) ? "not implemented" : "not in the table"}`);
    }
    return entries.flatMap((e) => {
        const run = e.action && actions[e.action];
        return run ? keysFor(e, mac).map((key) => ({key, run})) : [];
    });
}

/**
 * An entry's keys, on a Mac or not.
 * @param {Entry} e
 * @param {boolean} mac
 */
export function keysFor(e, mac) {
    return (mac && e.mac) || e.keys;
}
