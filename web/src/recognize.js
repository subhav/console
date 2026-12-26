/**
 * What's in a line of output, beyond its text: recognized by its shape, so
 * the view can show it for what it is. Recognizers come in two sorts:
 *
 *   - A line recognizer says what the whole line is, such as a log record,
 *     with its level and the parts it has (time, source, level, keys). The
 *     first to recognize a line wins.
 *   - A range recognizer finds things anywhere in a line, such as URLs, as
 *     a terminal's URL detection does. All of them apply.
 *
 * Both give marks, ranges of the line's text, which annotate() applies to the
 * line's styled spans. A program's own links (OSC 8) win over any found, and
 * the first link found for a range wins over later ones.
 *
 * Every line is looked at, so each recognizer has a guard, which says
 * cheaply which lines it could find something in: the characters such a
 * line starts with, or text it must contain. Lines are dispatched by their
 * first character, so a recognizer costs nothing on lines it can't match.
 *
 * A line isn't an error, on stderr or not, unless its level says so; and a
 * record's timestamp and source are less to read than its message.
 */

/**
 * @typedef {import("./style.js").Line} Line
 * @typedef {import("./style.js").Span} Span
 * @typedef {"debug" | "info" | "warn" | "error"} Level
 * @typedef {"time" | "source" | "level" | "key" | "pass"} Part
 * @typedef {{start: number, end: number, part?: Part, link?: string}} Mark
 *   a range of a line's text, and what it is: a part of the line's kind,
 *   a link, or both
 * @typedef {{kind: "log", level: Level | null, marks: Mark[]}} Kind
 * @typedef {{kind: "log" | null, level: Level | null, marks: Mark[]}} Found
 * @typedef {{starts: string} | {contains: string}} Guard the characters a
 *   line it can recognize starts with, or text the line contains
 * @typedef {{dir?: string}} Context where the output came from: dir, the
 *   directory its relative paths are in
 * @typedef {{guard: Guard, find: (text: string) => Kind | null}} LineRecognizer
 * @typedef {{guard: {contains: string}, find: (text: string, context: Context) => Mark[]}} RangeRecognizer
 */

/** @type {RangeRecognizer[]} */
const RANGE_RECOGNIZERS = [
    {guard: {contains: "://"}, find: urls},
];

/**
 * @param {string} text a line, without its newline
 * @param {Context} [context]
 * @returns {Found}
 */
export function recognize(text, context = {}) {
    /** @type {Found} */
    const found = {kind: null, level: null, marks: []};
    /** @type {Mark[]} in order, none overlapping */
    let links = [];
    for (const r of RANGE_RECOGNIZERS) {
        if (!text.includes(r.guard.contains)) continue;
        const more = r.find(text, context).filter((m) => !overlaps(links, m));
        if (more.length) links = [...links, ...more].sort((a, b) => a.start - b.start);
    }
    found.marks.push(...links);
    return found;
}

/**
 * Whether a mark overlaps any of marks, which are in order and don't overlap.
 * @param {Mark[]} marks
 * @param {Mark} m
 */
function overlaps(marks, m) {
    // The first that ends after m starts.
    let [lo, hi] = [0, marks.length];
    while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if (marks[mid].end <= m.start) lo = mid + 1;
        else hi = mid;
    }
    return lo < marks.length && marks[lo].start < m.end;
}

/**
 * A line's spans split where marks start and end, each piece with the marks'
 * parts it's in and their link, unless the program gave it one. Returns one
 * piece per span if there are no marks.
 * @param {Line} line
 * @param {Mark[]} marks
 * @returns {{span: Span, parts: Part[]}[]}
 */
export function annotate(line, marks) {
    if (!marks.length) return line.map((span) => ({span, parts: []}));
    // The line cut into segments where marks start and end, each with the
    // marks it's in, by one sweep over the marks in order.
    const cuts = [...new Set(marks.flatMap((m) => [m.start, m.end]))].sort((a, b) => a - b);
    const sorted = [...marks].sort((a, b) => a.start - b.start);
    /** @type {{start: number, end: number, parts: Part[], link?: string}[]} */
    const segments = [];
    /** @type {Mark[]} */
    let active = [];
    let next = 0;
    for (let k = 0; k + 1 < cuts.length; k++) {
        const [start, end] = [cuts[k], cuts[k + 1]];
        active = active.filter((m) => m.end > start);
        while (next < sorted.length && sorted[next].start <= start) active.push(sorted[next++]);
        if (!active.length) continue;
        /** @type {Part[]} */
        const parts = [];
        for (const m of active) if (m.part) parts.push(m.part);
        segments.push({start, end, parts, link: active.find((m) => m.link)?.link});
    }
    /** @type {{span: Span, parts: Part[]}[]} */
    const out = [];
    let pos = 0; // of the span in the line's text
    let seg = 0;
    for (const span of line) {
        const end = pos + span.text.length;
        let at = pos;
        /** @param {number} to @param {Part[]} parts @param {string | undefined} link */
        const piece = (to, parts, link) => {
            if (to <= at) return;
            const style = link && !span.style?.link ? {...span.style, link} : span.style;
            out.push({span: {text: span.text.slice(at - pos, to - pos), style}, parts});
            at = to;
        };
        while (seg < segments.length && segments[seg].end <= at) seg++;
        for (let k = seg; k < segments.length && segments[k].start < end; k++) {
            const g = segments[k];
            piece(Math.max(g.start, at), [], undefined);
            piece(Math.min(g.end, end), g.parts, g.link);
        }
        piece(end, [], undefined);
        pos = end;
    }
    return out;
}

/**
 * URLs written as plain text: a scheme and "://", up to a space or a quote.
 * Trailing punctuation that usually ends a sentence or encloses the URL is
 * trimmed.
 */
const URL_TEXT = /\b(?:https?|file):\/\/[^\s<>"'`]+/g;

/**
 * Links in a line's text, as a terminal's URL detection finds them.
 * @param {string} text
 * @returns {Mark[]}
 */
function urls(text) {
    /** @type {Mark[]} */
    const marks = [];
    for (const m of text.matchAll(URL_TEXT)) {
        const uri = trimURL(m[0]);
        if (uri.length > m[0].indexOf("://") + 3) marks.push({start: m.index, end: m.index + uri.length, link: uri});
    }
    return marks;
}

/**
 * A URL found in text without what likely isn't part of it: a sentence's
 * final punctuation, or a closing bracket with no opening one in the URL.
 * @param {string} url
 */
function trimURL(url) {
    for (;;) {
        const last = url.at(-1) ?? "";
        const open = {")": "(", "]": "[", "}": "{"}[last];
        if (".,;:!?".includes(last)) url = url.slice(0, -1);
        else if (open && url.split(open).length <= url.split(last).length - 1) url = url.slice(0, -1);
        else return url;
    }
}
