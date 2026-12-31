/**
 * Matching keys against specs, and running the first binding that matches.
 * Which keys do what is in keymap.js.
 *
 * A key is written like CodeMirror's: modifiers, then the key's name as
 * KeyboardEvent.key gives it, joined by "-": "Ctrl-l", "Shift-ArrowLeft",
 * "Space", "G". "Mod" is Cmd on a Mac and Ctrl elsewhere, as in
 * CodeMirror. A character typed on its own, like "G" or "/", already says
 * whether Shift was down, so Shift isn't checked for it; with Ctrl, Cmd or
 * Alt it is, and the letter's case is ignored: "Ctrl-Shift-c".
 *
 * @typedef {Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">} KeyLike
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
    if (key !== name) return false;
    if (e.ctrlKey !== mods.has("Ctrl") || e.metaKey !== mods.has("Meta") || e.altKey !== mods.has("Alt")) return false;
    if ((named.length !== 1 || chord) && e.shiftKey !== mods.has("Shift")) return false;
    return true;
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
