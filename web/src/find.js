/**
 * Finding text in the console's output. Matches are plain text, ignoring
 * case unless the query has a capital letter, as the server's pager
 * matches (matcher in internal/pager/stream.go).
 */

/** At most this many matches are found, so a short query in long output stays fast. */
export const MAX_MATCHES = 10_000;

/**
 * Where query occurs in text, without overlaps.
 * @param {string} text
 * @param {string} query
 * @param {number} [max]
 * @returns {number[]} start offsets
 */
export function matchOffsets(text, query, max = MAX_MATCHES) {
    if (!query) return [];
    // Lowercasing can change a string's length (İ); then case is kept, so
    // offsets stay true.
    let haystack = text;
    if (query.toLowerCase() === query) {
        const lower = text.toLowerCase();
        if (lower.length === text.length) haystack = lower;
    }
    /** @type {number[]} */
    const found = [];
    for (let i = haystack.indexOf(query); i >= 0 && found.length < max; i = haystack.indexOf(query, i + query.length)) {
        found.push(i);
    }
    return found;
}

/**
 * Finds query in the text under root, a line of output or a command's input.
 * The prompt that a line follows (.lead) is another's, and skipped, and so
 * is what a button says.
 * @param {Element} root
 * @param {string} query
 */
export function findIn(root, query) {
    /** @type {Text[]} */
    const nodes = [];
    let text = "";
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
        const node = /** @type {Text} */ (walker.currentNode);
        if (node.parentElement?.closest(".lead, button")) continue;
        nodes.push(node);
        text += node.data;
    }

    let i = 0; // the node reached
    let start = 0; // and where it starts in text
    /**
     * Which node has the character at an offset, and where in it. Asked for
     * in order.
     * @param {number} offset
     * @returns {[Text, number]}
     */
    const position = (offset) => {
        while (offset >= start + nodes[i].length) start += nodes[i++].length;
        return [nodes[i], offset - start];
    };
    return matchOffsets(text, query).map((offset) => {
        const [startContainer, startOffset] = position(offset);
        const [endContainer, last] = position(offset + query.length - 1);
        return new StaticRange({startContainer, startOffset, endContainer, endOffset: last + 1});
    });
}
