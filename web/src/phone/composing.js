/**
 * Android's keyboards write a word at a time: letters are being composed till
 * it's done, which the console waits for, as for an accent or Japanese on a
 * computer. A program that reads keys is to have each letter as it's typed:
 * it's sent as the word changes, with what the keyboard changes of it taken
 * back first, as if by Backspace.
 */

const BACKSPACE = "\x7f";

/** @param {EventTarget | null} target */
const isRawInput = (target) => target instanceof HTMLTextAreaElement && target.classList.contains("raw-input");

/**
 * What to type to turn a word into another.
 * @param {string} from
 * @param {string} to
 */
export function retyped(from, to) {
    const was = [...from], is = [...to];
    let same = 0;
    while (same < was.length && was[same] === is[same]) same++;
    return BACKSPACE.repeat(was.length - same) + is.slice(same).join("");
}

/**
 * @param {import("../console/console.js").ConsoleElement} view
 * @param {import("../console/session.js").Session<any>} session
 */
export function typeAsComposed(view, session) {
    let sent = "";
    /** @param {HTMLTextAreaElement} field */
    const send = (field) => {
        const data = retyped(sent, field.value);
        if (data) session.input(data);
        sent = field.value;
    };
    view.addEventListener("input", (e) => {
        if (isRawInput(e.target) && /** @type {InputEvent} */ (e).isComposing) send(/** @type {HTMLTextAreaElement} */ (e.target));
    }, true);
    view.addEventListener("compositionend", (e) => {
        if (!isRawInput(e.target)) return;
        e.stopPropagation(); // it's sent
        const field = /** @type {HTMLTextAreaElement} */ (e.target);
        send(field);
        sent = field.value = "";
    }, true);
    // The field is always empty between words, with nothing for it to delete.
    view.addEventListener("beforeinput", (e) => {
        if (isRawInput(e.target) && !e.isComposing && e.inputType === "deleteContentBackward") session.input(BACKSPACE);
    }, true);
}
