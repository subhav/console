/**
 * Keys as a terminal sends them, for a program reading keys (its terminal
 * in non-canonical mode): what xterm sends, which every terminal program
 * understands. Text isn't here: it comes from input events, so that
 * dead keys, IMEs and pastes work.
 *
 * @typedef {Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">} KeyLike
 */

/** Keys whose sequence is CSI <final>, or CSI 1;<mods> <final> with modifiers. */
/** @type {Record<string, string>} */
const CSI_FINAL = {ArrowUp: "A", ArrowDown: "B", ArrowRight: "C", ArrowLeft: "D", Home: "H", End: "F"};

/** Keys whose sequence is CSI <n> ~, or CSI <n>;<mods> ~. */
/** @type {Record<string, number>} */
const CSI_TILDE = {
    Insert: 2, Delete: 3, PageUp: 5, PageDown: 6,
    F5: 15, F6: 17, F7: 18, F8: 19, F9: 20, F10: 21, F11: 23, F12: 24,
};

/** F1 to F4: SS3 <final>, or CSI 1;<mods> <final>. */
/** @type {Record<string, string>} */
const SS3_FINAL = {F1: "P", F2: "Q", F3: "R", F4: "S"};

/** Ctrl with these makes the control character that isn't a letter's. */
/** @type {Record<string, string>} */
const CTRL_PUNCT = {" ": "\x00", "@": "\x00", "2": "\x00", "[": "\x1b", "\\": "\x1c", "]": "\x1d", "^": "\x1e", "6": "\x1e", "_": "\x1f", "-": "\x1f", "?": "\x7f", "/": "\x1f"};

/**
 * What a key sends, or null if it's text (sent by the input event) or
 * sends nothing.
 * @param {KeyLike} e
 * @param {{appCursor?: boolean, mac?: boolean}} [modes] the terminal's modes
 *     the program set: appCursor, application cursor keys (DECCKM), in which
 *     arrows, Home and End send SS3 rather than CSI; and mac, where Option
 *     with a character types it (Option-F is ƒ), as in Terminal.app, rather
 *     than sending ESC first
 * @returns {string | null}
 */
export function encodeKey(e, modes = {}) {
    if (e.metaKey) return null;
    // xterm's modifier parameter: 1, plus 1 for Shift, 2 for Alt, 4 for Ctrl.
    const mods = 1 + (e.shiftKey ? 1 : 0) + (e.altKey ? 2 : 0) + (e.ctrlKey ? 4 : 0);
    const alt = e.altKey ? "\x1b" : "";
    const k = e.key;
    if (k in CSI_FINAL) {
        if (mods > 1) return `\x1b[1;${mods}${CSI_FINAL[k]}`;
        return modes.appCursor ? `\x1bO${CSI_FINAL[k]}` : `\x1b[${CSI_FINAL[k]}`;
    }
    if (k in CSI_TILDE) return mods > 1 ? `\x1b[${CSI_TILDE[k]};${mods}~` : `\x1b[${CSI_TILDE[k]}~`;
    if (k in SS3_FINAL) return mods > 1 ? `\x1b[1;${mods}${SS3_FINAL[k]}` : `\x1bO${SS3_FINAL[k]}`;
    switch (k) {
        case "Enter": return `${alt}\r`;
        case "Backspace": return `${alt}${e.ctrlKey ? "\x08" : "\x7f"}`;
        case "Tab": return e.shiftKey ? "\x1b[Z" : `${alt}\t`;
        case "Escape": return "\x1b";
    }
    if (k.length !== 1) return null; // a modifier alone, or a key that sends nothing
    if (e.ctrlKey) {
        const code = k.toUpperCase().charCodeAt(0);
        if (code >= 65 && code <= 90) return `${alt}${String.fromCharCode(code - 64)}`;
        // Ctrl+Alt is also AltGr on Windows, which types characters such
        // as @ on some layouts: those are text.
        if (k in CTRL_PUNCT && !e.altKey) return CTRL_PUNCT[k];
        return null;
    }
    // Alt with a character: ESC first, as xterm's metaSendsEscape. (Without
    // Ctrl: AltGr, which some layouts type characters with, is Ctrl+Alt.)
    if (e.altKey && !modes.mac) return `\x1b${k}`;
    return null;
}
