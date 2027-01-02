/**
 * What the browser would do with keys, where the page is an app.
 */
import {KEYMAP} from "./keymap.js";
import {MAC, keysFor, matches} from "../ui/keys.js";

/** The keys left to the browser (see keepFromBrowser). */
const BROWSER_KEYS = KEYMAP.browser.flatMap((e) => keysFor(e, MAC));

/**
 * Whether text is edited at target: the prompt, the find box, a program's
 * input.
 * @param {EventTarget | null} target
 */
function editable(target) {
    return target instanceof HTMLElement && (target.isContentEditable || target.matches("input, textarea"));
}

/**
 * Whether e is one of the platform's text editing keys: select all, cut,
 * paste, undo, redo, and moving or deleting by word or line.
 * @param {KeyboardEvent} e
 */
function editingKey(e) {
    // Alt-Home and the like are the browser's (Alt-Backspace is ours).
    if (e.altKey) return false;
    return /^(Arrow\w+|Home|End|Backspace|Delete|Insert)$/.test(e.key) || ["a", "x", "v", "z", "y"].includes(e.key.toLowerCase());
}

/**
 * Whether the key comes with text selected: in a text field, or on the page.
 * @param {KeyboardEvent} e
 */
export function textSelected(e) {
    const t = e.target;
    return t instanceof HTMLInputElement || t instanceof HTMLTextAreaElement ? t.selectionStart !== t.selectionEnd : !getSelection()?.isCollapsed;
}

/**
 * The browser's own shortcuts, for a key nothing here took: off, as in a
 * native app, so a stray Ctrl-S, F5 or Alt-Left doesn't save, reload or
 * leave the page. Text editing keeps its keys where text is edited, as
 * does copying anywhere; and the "browser" keys in keymap.js keep theirs.
 * @param {KeyboardEvent} e
 */
export function keepFromBrowser(e) {
    if (e.defaultPrevented || e.isComposing || ["Control", "Shift", "Alt", "Meta", "AltGraph"].includes(e.key)) return;
    // App shortcuts: Cmd on a Mac (where Ctrl and Option keys edit or
    // type), Ctrl or Alt elsewhere; and the function keys.
    const command = MAC ? e.metaKey : (e.ctrlKey || e.altKey) && !e.getModifierState("AltGraph");
    if (!command && !/^F\d+$/.test(e.key)) return;
    if (BROWSER_KEYS.some((k) => matches(e, k))) return;
    if (matches(e, "Mod-c") || matches(e, "Ctrl-Insert")) return;
    if (editable(e.target) && editingKey(e)) return;
    e.preventDefault();
}
