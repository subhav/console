// What a line of output is, beyond its text: recognized by its shape, so the
// view can show it for what it is. Each recognizer takes a line's text and
// says what it found, or nothing; the first to find something wins.
//
// So far: Go's log records, from the log package and from log/slog's text
// and JSON handlers. A log record on stderr isn't an error unless its level
// says so, and its timestamp and source are less to read than its message.

/**
 * @typedef {"debug" | "info" | "warn" | "error"} Level
 * @typedef {"time" | "source" | "level" | "key"} Part
 * @typedef {{start: number, end: number, part: Part}} Mark
 * @typedef {{kind: "log", level: Level | null, marks: Mark[]}} Found
 */

/** @type {((text: string) => Found | null)[]} */
const RECOGNIZERS = [goLog, slogText, slogJSON];

/**
 * @param {string} text a line, without its newline
 * @returns {Found | null}
 */
export function recognize(text) {
    for (const r of RECOGNIZERS) {
        const found = r(text);
        if (found) return found;
    }
    return null;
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
 * @returns {Found | null}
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
    /** @type {Mark[]} */
    const marks = [];
    PAIR.lastIndex = from;
    for (const m of text.matchAll(PAIR)) {
        if (m.index < from) continue;
        // In slog's default handler, the message comes first, unquoted: only
        // pairs that run to the end of the line are its attributes.
        if (!all && !isTail(text, m.index)) continue;
        marks.push({start: m.index, end: m.index + m[1].length + 1, part: "key"});
    }
    return marks;
}

/**
 * Whether text from `at` is all key=value pairs.
 * @param {string} text
 * @param {number} at
 */
function isTail(text, at) {
    return /^(?:[^\s="]+=(?:"(?:[^"\\]|\\.)*"|\S*)(?: |$))+$/.test(text.slice(at));
}

// slog.TextHandler: time=… level=… msg=… then attributes. The time may be
// left out (ReplaceAttr does it in tests).
const SLOG_TEXT = /^(?:time=\S+ )?level=(\S+) /;

/**
 * @param {string} text
 * @returns {Found | null}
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
 * @returns {Found | null}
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
