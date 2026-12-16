/**
 * Finding text in the console's output. Matches are plain text, ignoring
 * case unless the query has a capital letter, as the server's pager
 * matches (internal/pager.Matcher).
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
 * @typedef {object} Match
 * @property {StaticRange} range
 * @property {number} offset its start in the text searched, for ordering
 */

/**
 * Finds query in the text under root, skipping elements that match skip.
 * Text in different cells never runs together into one match.
 * @param {Element} root
 * @param {string} query
 * @param {string} skip a selector
 * @returns {Match[]}
 */
export function findIn(root, query, skip) {
    /** @type {Text[]} */
    const nodes = [];
    /** @type {number[]} each node's start in text */
    const starts = [];
    let text = "";
    /** @type {Element | null} */
    let cell = null;
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT, {
        acceptNode: (node) => node instanceof Element && node.matches(skip)
            ? NodeFilter.FILTER_REJECT // and everything in it
            : node instanceof Text ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_SKIP,
    });
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const t = /** @type {Text} */ (node);
        const owner = t.parentElement?.closest(".cell") ?? null;
        if (owner !== cell) {
            text += "\0"; // matches nothing
            cell = owner;
        }
        nodes.push(t);
        starts.push(text.length);
        text += t.data;
    }

    /** @param {number} offset */
    const position = (offset) => {
        // The last node starting at or before offset.
        let lo = 0, hi = starts.length - 1;
        while (lo < hi) {
            const mid = (lo + hi + 1) >> 1;
            if (starts[mid] <= offset) lo = mid;
            else hi = mid - 1;
        }
        return {node: nodes[lo], offset: offset - starts[lo]};
    };
    return matchOffsets(text, query).map((offset) => {
        const start = position(offset);
        const end = position(offset + query.length - 1);
        return {
            offset,
            range: new StaticRange({
                startContainer: start.node, startOffset: start.offset,
                endContainer: end.node, endOffset: end.offset + 1,
            }),
        };
    });
}
