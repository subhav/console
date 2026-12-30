/**
 * The answers a program says its question has, as in "Overwrite? [y/N] ", for a
 * button each. Only how they're written says so, whatever the program is.
 *
 * @typedef {object} Answer
 * @property {string} text on its button, as the program has it
 * @property {string} send what to type for it
 * @property {boolean} [usual] whether it's what Enter by itself would do
 */

/** The choices, in brackets at the end: "(yes/no/[fingerprint])", "[y,n,q,?]? ". */
const CHOICES = /[([]((?:[^()[\]]|\[[^()[\]]*\]|\([^()[\]]*\))+)[)\]][\s?:>]*$/;

/** The most there are buttons for. */
const MOST = 12;

/**
 * @param {string} prompt
 * @returns {Answer[]} none, if it doesn't say
 */
export function answersTo(prompt) {
    if (/\b(press|hit)\b[^.?]*\b(enter|return)\b/i.test(prompt)) return [{text: "Enter", send: "", usual: true}];
    const inside = CHOICES.exec(prompt)?.[1];
    if (!inside) return [];
    const letters = inside.includes(",");
    const words = inside.split(letters ? "," : "/").map((w) => w.trim());
    if (words.length < 2 || words.length > 2 * MOST) return [];
    // A path, a branch's name and such are written alike.
    if (!words.some((w) => /^\W?(y|n|yes|no)\W?$/i.test(w)) && words.some((w) => w.length > 1)) return [];
    // The usual one is marked, by a capital where the others have none, or by
    // brackets. In a list of letters, a capital is another letter.
    const capitals = letters ? [] : words.filter((w) => /^\p{Lu}/u.test(w));
    /** @type {Answer[]} */
    const answers = [];
    for (const word of words) {
        const marked = /^[[(](.*)[\])]$/.exec(word)?.[1];
        if (marked && marked.length > 3) continue; // what to type, not a word to: "[fingerprint]"
        const text = marked ?? word;
        if (!/^(\p{L}[\p{L}\d-]{0,11}|\d{1,3}|[?!/])$/u.test(text)) return [];
        const usual = Boolean(marked) || capitals.length === 1 && capitals[0] === word;
        answers.push({text, send: usual ? text.toLowerCase() : text, usual});
    }
    return answers.length <= MOST ? answers : [];
}
