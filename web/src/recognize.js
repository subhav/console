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
/** The first letters of the level words, either case. */
const LEVEL_STARTS = "efwhnidpEFWHNIDP";
/** The first letters of the months. */
const MONTH_STARTS = "JFMASOND";

/** @type {LineRecognizer[]} In order: the first to find something wins. */
export const LINE_RECOGNIZERS = [
    {guard: {contains: "/server.fish"}, find: ourTrace},
    {guard: {contains: "__rc_"}, find: ourTrace},
    {guard: {starts: `${DIGITS}[`}, find: timestamped},
    {guard: {starts: "["}, find: kernel},
    {guard: {starts: DIGITS}, find: goLog},
    {guard: {starts: "IWEF"}, find: klog},
    {guard: {starts: MONTH_STARTS}, find: syslog},
    {guard: {contains: "level="}, find: logfmt},
    {guard: {starts: "{"}, find: logJSON},
    {guard: {contains: '] "'}, find: accessLog},
    {guard: {starts: " -FEPnot"}, find: testResult},
    {guard: {starts: `${LEVEL_STARTS}C[`}, find: levelled},
    {guard: {contains: "Error"}, find: exception},
    {guard: {contains: "Exception"}, find: exception},
    {guard: {starts: "mgCPt"}, find: tool},
    // A compiler's diagnostic starts with the file it's about.
    {guard: {contains: ": "}, find: located},
];

/** @type {RangeRecognizer[]} */
export const RANGE_RECOGNIZERS = [
    {guard: {contains: "://"}, find: urls},
    {guard: {contains: ":"}, find: locations},
    {guard: {contains: " line "}, find: locations},
    {guard: {contains: 'File "'}, find: pythonFrame},
];

/** See ourTrace. Nothing after the location: a message there is the error's. */
const OUR_TRACE = /^in function '__rc_\w+'|^\s+called on line \d+ of file \S.*\/console-\d+\/server\.fish$|^\/\S*\/console-\d+\/server\.fish \(line \d+\):\s*$/;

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
                found = {...kind, marks: [...kind.marks]};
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

// logfmt: time=… level=… msg=… then attributes, as slog.TextHandler, logrus
// and Prometheus write it, with at most a few keys before the level.
const LOGFMT = /^(?:[\w.]+=(?:"[^"]*"|[^\s"]+) ){0,3}level=(\w[\w+-]*)(?: |$)/;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function logfmt(text) {
    const m = LOGFMT.exec(text);
    const lvl = m && (level(m[1]) ?? WORDS[m[1].toLowerCase()]);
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
        : typeof n === "string" ? level(n) ?? WORDS[n.toLowerCase()] : undefined;
    return lvl ? {kind: "log", level: lvl, marks: []} : null;
}

// A level word and a colon, at the start of a line, as git, cargo, gcc and
// many others write a diagnostic: "error: …", "warning[E0001]: …",
// "error TS2322: …" (tsc). npm writes "npm WARN …" and "npm ERR! …".
const LEVEL = "(?<level>fatal error|error|fatal|warning|warn|hint|note|info|debug|panic)(?:\\[[\\w-]+\\]| [A-Z]+\\d+)?: ";
const LEVELLED = new RegExp(`^${LEVEL}`, "di");
const NPM = /^npm (?<level>ERR!|WARN|error|warn|notice) /d;
// "[ERROR] …", as Maven and many scripts write; and Python's logging, with
// no more set up than basicConfig(): "WARNING:app.db:…".
const BRACKETED = /^\[(?<level>error|fatal|warning|warn|info|debug|trace)\]:? /di;
const PYTHON = /^(?<level>CRITICAL|ERROR|WARNING|INFO|DEBUG):(?<source>[\w.]+):/d;
// A compiler puts the file it's about first: "main.c:3:5: error: …",
// "a.ts(3,5): error TS2322: …", "a.ts:3:5 - error TS2322: …"; or a program,
// itself: "ld: error: …".
const LOCATED = new RegExp(`^(?<source>[^\\s:()]+(?::\\d+(?::\\d+)?|\\(\\d+,\\d+\\))?)(?::| -) ${LEVEL}`, "di");

/** @type {Record<string, Level>} */
const WORDS = {
    log: "info", critical: "error", crit: "error", alert: "error", emerg: "error", panic: "error", severe: "error",
    error: "error", "fatal error": "error", fatal: "error", "err!": "error", err: "error",
    warning: "warn", warn: "warn",
    hint: "info", note: "info", info: "info", notice: "info",
    debug: "debug", trace: "debug",
};

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function levelled(text) {
    return marked(LEVELLED.exec(text) ?? NPM.exec(text) ?? BRACKETED.exec(text) ?? PYTHON.exec(text));
}

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function located(text) {
    return marked(LOCATED.exec(text));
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
    for (const part of /** @type {Part[]} */ (["time", "source", "level", "pass"])) {
        const at = m.indices?.groups?.[part];
        if (at) marks.push({start: at[0], end: at[1], part});
    }
    marks.sort((a, b) => a.start - b.start);
    return {kind: "log", level: WORDS[m.groups?.level?.toLowerCase() ?? ""] ?? null, marks};
}

// A date and time, or a time, then a level, in capitals or brackets, with at
// most two words between: the thread, the logger's name. Rust's tracing and
// env_logger ("[2026-12-22T10:00:00Z INFO  app] …"), log4j and logback,
// Python's usual formats ("… 10:00:00,123 - app.db - ERROR - …"), nginx's
// error log ("2026/12/22 10:00:00 [error] …").
const TIMESTAMPED = new RegExp([
    /^\[?(?<time>(?:\d{4}[-/]\d\d[-/]\d\d[T ])?\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z| ?[+-]\d\d:?\d\d| UTC| [A-Z]{2,4}T(?= ))?)\]?/,
    /(?:[ |:-]{1,5}(?:\[[^\]]{0,60}\]|\w[\w.:/@-]{0,60})){0,2}?[ |:-]{1,5}/,
    /(?:\[(?<bracketed>emerg|alert|crit|critical|fatal|error|warning|warn|notice|info|debug|trace)\]|\[?(?<level>CRITICAL|FATAL|SEVERE|ERROR|WARNING|WARN|INFO|DEBUG|TRACE|PANIC|LOG(?=:))\b)/,
].map((r) => r.source).join(""), "d");

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function timestamped(text) {
    // slog's default handler writes much the same: goLog knows its keys.
    if (LOG_HEADER.exec(text)?.groups?.level) return null;
    const m = TIMESTAMPED.exec(text);
    const at = m?.indices?.groups;
    const lvl = at?.level ?? at?.bracketed;
    if (!at?.time || !lvl) return null;
    return {
        kind: "log",
        level: WORDS[text.slice(...lvl).toLowerCase()],
        marks: [{start: at.time[0], end: at.time[1], part: "time"}, {start: lvl[0], end: lvl[1], part: "level"}],
    };
}

// Kubernetes' and Google's logs: "E1222 10:00:00.123456   12 main.go:3] …".
const KLOG = /^(?<level>[IWEF])(?<time>\d{4} \d\d:\d\d:\d\d\.\d+) +\d+ (?<source>[^\s\]]+:\d+)\] /d;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function klog(text) {
    const kind = marked(KLOG.exec(text));
    if (kind) kind.level = text[0] === "W" ? "warn" : text[0] === "I" ? "info" : "error";
    return kind;
}

// syslog's and journalctl's: "Dec 22 10:00:00 host sshd[123]: …".
const SYSLOG = /^(?<time>(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) [ \d]\d \d\d:\d\d:\d\d) (?<source>\S+ [^\s:[]+(?:\[\d+\])?):/d;

// The kernel's, from dmesg: seconds since it started.
const KERNEL = /^\[ *(?<time>\d+\.\d{6})\] /d;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function kernel(text) {
    return marked(KERNEL.exec(text));
}

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function syslog(text) {
    return marked(SYSLOG.exec(text));
}

// A web server's access log, as Apache, nginx and Python's http.server have
// it: '127.0.0.1 - - [22/Dec/2026 10:00:00] "GET / HTTP/1.1" 200 -'.
const ACCESS_LOG = /^\S+ \S+ \S+ \[(?<time>\d\d\/\w{3}\/\d{4}[: ][^\]]+)\] "[^"]*" (?<status>[1-5]\d\d)\b/d;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function accessLog(text) {
    const m = ACCESS_LOG.exec(text);
    const kind = marked(m);
    const status = m?.indices?.groups?.status;
    if (!kind || !status) return null;
    // The server's failures are errors, and the client's of note.
    const of = text[status[0]];
    kind.level = of === "5" ? "error" : of === "4" ? "warn" : null;
    if (kind.level) kind.marks.push({start: status[0], end: status[1], part: "level"});
    return kind;
}

// A test's result, or a file's: go test's ("--- FAIL: TestX", "ok  \tpkg"),
// TAP's ("not ok 1 - x"), cargo's ("test x ... FAILED") and pytest's
// ("FAILED a.py::test_x - …").
const FAILED = /^(?: *--- (?<level>FAIL): | *(?<tap>not ok) \d+\b(?!.*# (?:TODO|SKIP))|(?<pkg>FAIL)(?:\t|$)|test \S.* \.\.\. (?<cargo>FAILED)$|(?<pytest>FAILED|ERROR) \S+\.py\b)/d;
const PASSED = /^(?: *--- (?<pass>PASS): | *(?<tap>ok) \d+\b|(?<pkg>ok|PASS)(?: *\t|$)|test \S.* \.\.\. (?<cargo>ok)$)/d;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function testResult(text) {
    const failed = FAILED.exec(text);
    const m = failed ?? PASSED.exec(text);
    const at = Object.values(m?.indices?.groups ?? {}).find(Boolean);
    if (!at) return null;
    return {kind: "log", level: failed ? "error" : null, marks: [{start: at[0], end: at[1], part: failed ? "level" : "pass"}]};
}

// Failures as certain tools say them: "make: *** [Makefile:3: x] Error 1",
// "CMake Error at …", "PHP Fatal error: …", Rust's "thread 'main' panicked at".
const TOOL = /^(?:g?make(?:\[\d+\])?: (?<level>\*\*\*) |CMake (?<cmake>Error|Warning)\b|PHP (?<php>(?:Fatal|Parse) error|Warning): |thread '[^']*'(?: \(\d+\))? (?<rust>panicked) at )/d;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function tool(text) {
    const at = Object.values(TOOL.exec(text)?.indices?.groups ?? {}).find(Boolean);
    if (!at) return null;
    return {kind: "log", level: text.slice(...at) === "Warning" ? "warn" : "error", marks: [{start: at[0], end: at[1], part: "level"}]};
}

// What a program died of: "ValueError: …" (Python, JavaScript), "Caused by:
// java.io.IOException: …"; or pytest's "E   ValueError: …".
const EXCEPTION = /^(?:E +|Uncaught |Caused by: |Exception in thread "[^"]*" )?(?:[\w$]+\.)*(?<level>[A-Z]\w*(?:Error|Exception))(?: \[\w+\])?(?:: |$)/d;

/**
 * @param {string} text
 * @returns {Kind | null}
 */
function exception(text) {
    const kind = marked(EXCEPTION.exec(text));
    if (kind) kind.level = "error";
    return kind;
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

// A file location, as compilers, linters, grep -n, test runners and stack
// traces write one: path:line or path:line:col. To tell it from a time
// (10:30:00) or a port (localhost:8080), the path has a slash in it or ends
// in an extension, though not one that ends a host's name, or is a Makefile
// or the like. tsc and MSVC write path(line,col), shells "path: line 3: ",
// and Perl and PHP "path line 3", "path on line 3". It doesn't start in the middle of a word, path or URL.
//
// Found from each line number back to the path's start, so the cost is one look
// at each number written so, not a regex tried at every position.
const LINE_NUMBER = /:(\d+)(?::(\d+))?(?![\d:]*\d)|\((\d+),(\d+)\)|: line (\d+)(?=: )|(?: on)? line (\d+)\b/g;
const PATH_CHAR = /[\w.@+\/-]/;
const PATH = /^(?:(?:[\w.@+-]*\/)+[\w.@+-]+|[\w.@+-]*[\w@+-]\.[A-Za-z]\w{0,9}|(?:GNUm|[Mm])akefile|Dockerfile)$/;
// With .org and .dev, which files end in too, only as a longer name.
const HOST = /^[\w.-]+\.(?:com|net|edu|gov|io|local|internal)$|^[\w-]+\.[\w.-]+\.(?:org|dev)$/;
// Java's stack frames have the file's name, but not where it is:
// "\tat com.app.Main.run(Main.java:12)".
const JAVA_FRAME = /^\s+at [\w.$\/<>@-]+\([\w$]+\.\w+:\d+\)/;

/**
 * File locations in a line's text, as links to the file at that line: a
 * file:// URI whose fragment is the line and column ("#12" or "#12:5").
 * @param {string} text
 * @param {Context} context
 * @returns {Mark[]}
 */
function locations(text, context) {
    /** @type {Mark[]} */
    const marks = [];
    if (JAVA_FRAME.test(text)) return marks;
    let after = 0; // the end of the last one found
    for (const m of text.matchAll(LINE_NUMBER)) {
        let start = m.index;
        while (start > after && PATH_CHAR.test(text[start - 1])) start--;
        const path = text.slice(start, m.index);
        if (!path || text[start - 1] === ":" || !PATH.test(path) || HOST.test(path)) continue;
        const uri = locationURI(path, m[1] ?? m[3] ?? m[5] ?? m[6], m[2] ?? m[4], context);
        if (!uri) continue;
        after = m.index + m[0].length;
        marks.push({start, end: after, link: uri});
    }
    return marks;
}

/**
 * @param {string} path
 * @param {string} line
 * @param {string | undefined} col
 * @param {Context} context
 * @returns {string | null}
 */
function locationURI(path, line, col, context) {
    const full = absolute(path, context.dir);
    return full && `file://${full.split("/").map(encodeURIComponent).join("/")}#${line}${col ? `:${col}` : ""}`;
}

// A frame of Python's traceback: '  File "app/db.py", line 12, in connect'.
// What wasn't in a file is said to be in "<stdin>" or the like.
const PYTHON_FRAME = /File "([^"<][^"]*)", line (\d+)/g;

/**
 * @param {string} text
 * @param {Context} context
 * @returns {Mark[]}
 */
function pythonFrame(text, context) {
    /** @type {Mark[]} */
    const marks = [];
    for (const m of text.matchAll(PYTHON_FRAME)) {
        const link = locationURI(m[1], m[2], undefined, context);
        if (link) marks.push({start: m.index + 'File "'.length, end: m.index + m[0].length, link});
    }
    return marks;
}

/**
 * A line of fish's stack trace that's about the console's own code
 * (server.fish), which runs the commands: "in function '__rc_run'", "called
 * on line 205 of file /tmp/console-123/server.fish", or the "/tmp/…
 * (line 2):" of an error in the command itself. It's quieter, not left out:
 * it's of use in finding a bug of ours.
 * @param {string} text
 * @returns {Kind | null}
 */
function ourTrace(text) {
    return OUR_TRACE.test(text) ? {kind: "log", level: "debug", marks: []} : null;
}

/**
 * A path made absolute from dir, without "." and ".." in it; or null if
 * it's relative and there's no dir.
 * @param {string} path
 * @param {string} [dir]
 */
function absolute(path, dir) {
    if (!path.startsWith("/")) {
        if (!dir) return null;
        path = `${dir}/${path}`;
    }
    /** @type {string[]} */
    const parts = [];
    for (const p of path.split("/")) {
        if (p === "..") parts.pop();
        else if (p && p !== ".") parts.push(p);
    }
    return `/${parts.join("/")}`;
}
