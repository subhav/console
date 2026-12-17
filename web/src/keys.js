/**
 * Key bindings as tables, so each context's keys read as a list and the
 * app-wide ones live in one place.
 *
 * A key is written like CodeMirror's: modifiers, then the key's name as
 * KeyboardEvent.key gives it, joined by "-": "Ctrl-l", "Shift-ArrowLeft",
 * "Space", "G". "Mod" is Ctrl or Cmd (Meta), whichever is pressed. A
 * single character, like "G" or "/", already says whether Shift was down,
 * so Shift isn't checked for it (but is for "Space").
 *
 * @typedef {Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">} KeyLike
 * @typedef {{key: string, run: (e: KeyboardEvent) => boolean | void}} Binding
 *     run returns false to let the key through, to the next binding or the
 *     browser.
 */

/**
 * @param {KeyLike} e
 * @param {string} spec
 */
export function matches(e, spec) {
    const parts = spec.split("-");
    const named = parts.pop() ?? "";
    const name = named === "Space" ? " " : named;
    const mods = new Set(parts);
    const key = e.key.length === 1 && (mods.has("Ctrl") || mods.has("Mod") || mods.has("Alt")) ? e.key.toLowerCase() : e.key;
    if (key !== name) return false;
    const mod = mods.has("Mod");
    if (mod ? !(e.ctrlKey || e.metaKey) : e.ctrlKey !== mods.has("Ctrl")) return false;
    if (!mod && e.metaKey !== mods.has("Meta")) return false;
    if (mod && e.ctrlKey && e.metaKey) return false;
    if (e.altKey !== mods.has("Alt")) return false;
    if (named.length !== 1 && e.shiftKey !== mods.has("Shift")) return false;
    return true;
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
