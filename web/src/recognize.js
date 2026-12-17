// What's in a line of output, beyond its text: recognized by its shape, so
// the view can show it for what it is. Recognizers come in two sorts:
//
//   - A line recognizer says what the whole line is, such as a log record,
//     with its level and the parts it has (time, source, level, keys). The
//     first to recognize a line wins.
//   - A range recognizer finds things anywhere in a line, such as URLs, as
//     a terminal's URL detection does. All of them apply.
//
// Both give marks, ranges of the line's text, which annotate() applies to the
// line's styled spans. A program's own links (OSC 8) win over any found.
//
// Line recognizers so far: Go's log records, from the log package and from
// log/slog's text and JSON handlers; and the lines many tools start with a
// level, such as git's "hint:" or a compiler's "main.c:3:5: warning:".
// Neither is an error, on stderr or not, unless its level says so, and a
// record's timestamp and source are less to read than its message.

/**
 * @typedef {import("./ansi.js").Line} Line
 * @typedef {import("./ansi.js").Span} Span
 * @typedef {"debug" | "info" | "warn" | "error"} Level
 * @typedef {"time" | "source" | "level" | "key"} Part
 * @typedef {{start: number, end: number, part?: Part, link?: string}} Mark
 *   a range of a line's text, and what it is: a part of the line's kind,
 *   a link, or both
 * @typedef {{kind: "log", level: Level | null, marks: Mark[]}} Kind
 * @typedef {{kind: "log" | null, level: Level | null, marks: Mark[]}} Found
 */

/** @type {((text: string) => Kind | null)[]} */
const LINE_RECOGNIZERS = [goLog, slogText, slogJSON, levelled];

/** Longer lines aren't log records or diagnostics, or not worth the look. */
const MAX_RECOGNIZED = 4096;

/** @type {((text: string) => Mark[])[]} */
const RANGE_RECOGNIZERS = [urls];

/**
 * @param {string} text a line, without its newline
 * @returns {Found}
 */
export function recognize(text) {
    /** @type {Found} */
    let found = {kind: null, level: null, marks: []};
    for (const r of text.length <= MAX_RECOGNIZED ? LINE_RECOGNIZERS : []) {
        const kind = r(text);
        if (kind) {
            found = {...kind, marks: [...kind.marks]};
            break;
        }
    }
    for (const r of RANGE_RECOGNIZERS) found.marks.push(...r(text));
    return found;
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
            const style = link && !span.style.link ? {...span.style, link} : span.style;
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
 * A slog level, which may be offset (INFO+2), as a Level: an offset level
 * counts as the named level at or below it.
 * @param {string} name e.g. "WARN" or "INFO+2"
 * @returns {Level | null}
 */
function level(name) {
    const m = /^(DEBUG|INFO|WARN|ERROR)([+-]\d+)?$/i.exec(name);
    if (!m) return null;
    const base = {debug: -4, info: 0, warn: 4, error: 8}[/** @type {Level} */ (m[1].toLowerCase())];
    const n = base + Number(m[2] ?? 0);
    return n >= 8 ? "error" : n >= 4 ? "warn" : n >= 0 ? "info" : "debug";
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
    if (!/^\d/.test(text)) return null;
    const m = LOG_HEADER.exec(text);
    if (!m?.indices?.groups) return null;
    const g = m.indices.groups;
    /** @type {Mark[]} */
    const marks = [];
    for (const part of /** @type {Part[]} */ (["time", "source", "level"])) {
        const at = g[part];
        if (at) marks.push({start: at[0], end: at[1], part});
    }
    const lvl = m.groups?.level ? level(m.groups.level) : null;
    // slog's default handler: key=value pairs after the message.
    if (lvl) marks.push(...keys(text, m[0].length, false));
    return {kind: "log", level: lvl, marks};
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
    /** @type {RegExpMatchArray[]} */
    const pairs = [];
    PAIR.lastIndex = from;
    for (const m of text.matchAll(PAIR)) if (/** @type {number} */ (m.index) >= from) pairs.push(m);
    let first = 0;
    if (!all) {
        // In slog's default handler, the message comes first, unquoted: only
        // pairs that run to the end of the line, one space apart, are its
        // attributes.
        first = pairs.length;
        let end = text.length;
        while (first > 0) {
            const m = pairs[first - 1];
            const at = /** @type {number} */ (m.index);
            if (at + m[0].length !== end) break;
            first--;
            end = at - 1;
        }
    }
    return pairs.slice(first).map((m) => {
        const at = /** @type {number} */ (m.index);
        return {start: at, end: at + m[1].length + 1, part: /** @type {Part} */ ("key")};
    });
}

// slog.TextHandler: time=… level=… msg=… then attributes. The time may be
// left out (ReplaceAttr does it in tests).
const SLOG_TEXT = /^(?:time=\S+ )?level=(\S+) /;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function slogText(text) {
    if (!(text.startsWith("time=") || text.startsWith("level="))) return null;
    const m = SLOG_TEXT.exec(text);
    const lvl = m && level(m[1]);
    if (!lvl) return null;
    const marks = keys(text, 0, true);
    for (const k of marks) {
        const name = text.slice(k.start, k.end - 1);
        if (name === "time") {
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
function slogJSON(text) {
    if (!text.startsWith("{") || !text.includes('"level"')) return null;
    let rec;
    try {
        rec = JSON.parse(text);
    } catch {
        return null;
    }
    if (typeof rec !== "object" || rec === null || typeof rec.level !== "string" || !("msg" in rec)) return null;
    const lvl = level(rec.level);
    return lvl ? {kind: "log", level: lvl, marks: []} : null;
}

// A level word and a colon, at the start of a line, as git, cargo, gcc and
// many others write a diagnostic: "error: …", "warning[E0001]: …",
// "error TS2322: …" (tsc). A compiler puts the file it's about first:
// "main.c:3:5: error: …", "a.ts(3,5): error TS2322: …". npm writes
// "npm WARN …" and "npm ERR! …".
const LEVELLED =
    /^(?:(?<source>[^\s:()]+(?::\d+(?::\d+)?:|\(\d+,\d+\):)) )?(?<level>error|fatal|warning|warn|hint|note|info|debug)(?:\[[\w-]+\]| [A-Z]+\d+)?: /di;
const NPM = /^npm (?<level>ERR!|WARN|notice) /d;

/** @type {Record<string, Level>} */
const WORDS = {error: "error", fatal: "error", "err!": "error", warning: "warn", warn: "warn", hint: "info", note: "info", info: "info", notice: "info", debug: "debug"};

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function levelled(text) {
    const m = LEVELLED.exec(text) ?? NPM.exec(text);
    const g = m?.indices?.groups;
    if (!m?.groups || !g) return null;
    /** @type {Mark[]} */
    const marks = [];
    if (g.source) marks.push({start: g.source[0], end: g.source[1] - 1, part: "source"});
    marks.push({start: g.level[0], end: g.level[1], part: "level"});
    return {kind: "log", level: WORDS[m.groups.level.toLowerCase()], marks};
}

/**
 * URLs written as plain text: a scheme and "://", up to a space or a quote.
 * Trailing punctuation that usually ends a sentence or encloses the URL is
 * trimmed.
 */
const URL_TEXT = /\b(?:https?|ftp|file):\/\/[^\s<>"'`]+/g;

/**
 * Links in a line's text, as a terminal's URL detection finds them.
 * @param {string} text
 * @returns {Mark[]}
 */
function urls(text) {
    if (!text.includes("://")) return [];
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
