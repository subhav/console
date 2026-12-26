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

const DIGITS = "0123456789";
/** @type {LineRecognizer[]} In order: the first to find something wins. */
const LINE_RECOGNIZERS = [
    {guard: {starts: DIGITS}, find: goLog},
    {guard: {contains: "level="}, find: logfmt},
    {guard: {starts: "{"}, find: logJSON},
];

/** @type {RangeRecognizer[]} */
const RANGE_RECOGNIZERS = [
    {guard: {contains: "://"}, find: urls},
];

/** Longer lines aren't log records or diagnostics, or not worth the look. */
const MAX_RECOGNIZED = 4096;

/**
 * Line recognizers by the first character of the lines they could match,
 * in order; and those for a line that starts with any other.
 * @type {Map<string, LineRecognizer[]>}
 */
const BY_START = new Map();
/** @type {LineRecognizer[]} */
const ANY_START = LINE_RECOGNIZERS.filter((r) => "contains" in r.guard);
for (const r of LINE_RECOGNIZERS) {
    if (!("starts" in r.guard)) continue;
    for (const ch of r.guard.starts) BY_START.set(ch, []);
}
for (const [ch, list] of BY_START) {
    for (const r of LINE_RECOGNIZERS) if ("contains" in r.guard || r.guard.starts.includes(ch)) list.push(r);
}

/**
 * @param {string} text a line, without its newline
 * @param {Context} [context]
 * @returns {Found}
 */
export function recognize(text, context = {}) {
    /** @type {Found} */
    let found = {kind: null, level: null, marks: []};
    if (text.length <= MAX_RECOGNIZED) {
        for (const r of BY_START.get(text[0]) ?? ANY_START) {
            if ("contains" in r.guard && !text.includes(r.guard.contains)) continue;
            const kind = r.find(text);
            if (kind) {
                found = kind;
                break;
            }
        }
    }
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

/** @type {Map<string, Level>} */
const WORDS = new Map(Object.entries({
    log: "info", critical: "error", crit: "error", alert: "error", emerg: "error", panic: "error", severe: "error",
    error: "error", "fatal error": "error", fatal: "error", "err!": "error", err: "error",
    warning: "warn", warn: "warn",
    hint: "info", note: "info", info: "info", notice: "info",
    debug: "debug", trace: "debug",
}));

/**
 * What a level's name says, or null if it isn't one. slog's may be offset
 * ("INFO+2"), and then count as the named level at or below.
 * @param {string} name in either case
 * @returns {Level | null}
 */
function level(name) {
    const m = /^(DEBUG|INFO|WARN|ERROR)([+-]\d+)$/i.exec(name);
    if (!m) return WORDS.get(name.toLowerCase()) ?? null;
    const base = {debug: -4, info: 0, warn: 4, error: 8}[/** @type {Level} */ (m[1].toLowerCase())];
    const n = base + Number(m[2]);
    return n >= 8 ? "error" : n >= 4 ? "warn" : n >= 0 ? "info" : "debug";
}

/**
 * What a pattern matched of a line, by its groups' names: the level, and
 * the parts to mark.
 * @param {RegExpExecArray | null} m
 * @returns {Kind | null}
 */
function marked(m) {
    if (!m) return null;
    /** @type {Mark[]} */
    const marks = [];
    for (const part of /** @type {Part[]} */ (["time", "source", "level"])) {
        const at = m.indices?.groups?.[part];
        if (at) marks.push({start: at[0], end: at[1], part});
    }
    marks.sort((a, b) => a.start - b.start);
    return {kind: "log", level: level(m.groups?.level ?? ""), marks};
}

// The log package's header: a date, a time or both (LstdFlags), with
// microseconds or not, then a file:line (Lshortfile, Llongfile), each
// optional but at least one of date and time. log/slog's default handler
// writes through it, adding a level after the header.
const LOG_HEADER =
    /^(?<time>(?:\d{4}\/\d\d\/\d\d \d\d:\d\d:\d\d|\d{4}\/\d\d\/\d\d|\d\d:\d\d:\d\d)(?:\.\d{6})?) (?:(?<source>\S+\.go:\d+):\s)?(?:(?<level>(?:DEBUG|INFO|WARN|ERROR)(?:[+-]\d+)?) )?/d;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function goLog(text) {
    const m = LOG_HEADER.exec(text);
    const kind = marked(m);
    // slog's default handler: key=value pairs after the message.
    if (m && kind?.level) kind.marks.push(...keys(text, m[0].length, false));
    return kind;
}

// key=value, with the value quoted when it needs to be.
const PAIR = /(?<=^| )([^\s="]+)=("(?:[^"\\]|\\.)*"|\S*)/g;

/**
 * The keys of key=value pairs in text from `from`.
 * @param {string} text
 * @param {number} from
 * @param {boolean} all every key, or only those after the message
 * @returns {Mark[]}
 */
function keys(text, from, all) {
    PAIR.lastIndex = from; // where matchAll starts
    const pairs = [...text.matchAll(PAIR)];
    let first = 0;
    if (!all) {
        // In slog's default handler, the message comes first, unquoted: only
        // pairs that run to the end of the line, one space apart, are its
        // attributes.
        first = pairs.length;
        let end = text.length;
        while (first > 0) {
            const m = pairs[first - 1];
            if (m.index + m[0].length !== end) break;
            first--;
            end = m.index - 1;
        }
    }
    return pairs.slice(first).map((m) => ({start: m.index, end: m.index + m[1].length + 1, part: "key"}));
}

// logfmt: time=… level=… msg=… then attributes, as slog.TextHandler, logrus
// and Prometheus write it, with at most a few keys before the level.
const LOGFMT = /^(?:[\w.]+=(?:"[^"]*"|[^\s"]+) ){0,3}level=(\w[\w+-]*)(?: |$)/;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function logfmt(text) {
    const m = LOGFMT.exec(text);
    const lvl = m && level(m[1]);
    if (!lvl) return null;
    const marks = keys(text, 0, true);
    for (const k of marks) {
        const name = text.slice(k.start, k.end - 1);
        if (name === "time" || name === "ts") {
            const end = text.indexOf(" ", k.end);
            marks.push({start: k.end, end: end < 0 ? text.length : end, part: "time"});
        } else if (name === "level") {
            marks.push({start: k.end, end: k.end + m[1].length, part: "level"});
        }
    }
    marks.sort((a, b) => a.start - b.start);
    return {kind: "log", level: lvl, marks};
}

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function logJSON(text) {
    if (!text.includes('"level"')) return null;
    let rec;
    try {
        rec = JSON.parse(text);
    } catch {
        return null;
    }
    if (typeof rec !== "object" || rec === null || !["msg", "message", "event"].some((k) => k in rec)) return null;
    // pino's and bunyan's levels are numbers: 10 is trace, 60 fatal.
    const n = rec.level;
    const lvl = typeof n === "number" ? (n >= 50 ? "error" : n >= 40 ? "warn" : n >= 30 ? "info" : "debug")
        : typeof n === "string" ? level(n) : null;
    return lvl ? {kind: "log", level: lvl, marks: []} : null;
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
