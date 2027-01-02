/**
 * What changed between two texts, by lines, as an agent's edits are shown.
 *
 * @typedef {{is: "same" | "removed" | "added", text: string}} DiffLine
 */

/** How many lines that stay the same are kept, on each side of what changed. */
const AROUND = 3;
/** With more to compare than this, lines times lines, what's between the same start and end is all said to have changed. */
const MOST = 1_000_000;

/**
 * @param {string} before
 * @param {string} after
 * @returns {DiffLine[]}
 */
export function diffLines(before, after) {
    const [a, b] = [before, after].map((text) => text === "" ? [] : text.replace(/\n$/, "").split("\n"));
    let start = 0;
    while (start < a.length && start < b.length && a[start] === b[start]) start++;
    let end = 0;
    while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) end++;
    const same = (/** @type {string[]} */ lines) => lines.map((text) => /** @type {DiffLine} */ ({is: "same", text}));
    return [
        ...same(a.slice(Math.max(0, start - AROUND), start)),
        ...changes(a.slice(start, a.length - end), b.slice(start, b.length - end)),
        ...same(a.slice(a.length - end, a.length - end + AROUND)),
    ];
}

/**
 * The fewest lines to remove from a and add to make b, those removed first.
 * @param {string[]} a
 * @param {string[]} b
 * @returns {DiffLine[]}
 */
function changes(a, b) {
    if (a.length * b.length > MOST) return [...a.map((text) => /** @type {DiffLine} */ ({is: "removed", text})), ...b.map((text) => /** @type {DiffLine} */ ({is: "added", text}))];
    // How many lines a from i, and b from j, have in common, in order.
    const common = Array.from({length: a.length + 1}, () => new Uint32Array(b.length + 1));
    for (let i = a.length - 1; i >= 0; i--) {
        for (let j = b.length - 1; j >= 0; j--) common[i][j] = a[i] === b[j] ? common[i + 1][j + 1] + 1 : Math.max(common[i + 1][j], common[i][j + 1]);
    }
    /** @type {DiffLine[]} */
    const lines = [];
    for (let i = 0, j = 0; i < a.length || j < b.length;) {
        if (i < a.length && j < b.length && a[i] === b[j]) {
            lines.push({is: "same", text: a[i]});
            i++;
            j++;
        } else if (i < a.length && (j === b.length || common[i + 1][j] >= common[i][j + 1])) lines.push({is: "removed", text: a[i++]});
        else lines.push({is: "added", text: b[j++]});
    }
    return lines;
}
