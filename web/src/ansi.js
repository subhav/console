/**
 * Renders terminal output (text with ANSI escape sequences) into styled lines,
 * incrementally.
 *
 * Like a terminal, only the last `rows` lines can change: the cursor can't
 * move above them. Lines that scroll past that are final, which keeps long
 * outputs cheap. Each byte is parsed once and each line is converted to spans
 * once.
 *
 * This deliberately supports only what line-oriented programs use:
 * - SGR colors and styles (16, 256 and 24-bit colors)
 * - carriage return and backspace (progress bars, spinners)
 * - cursor up/down/left/right/column within the live lines
 * - erase in line / erase below
 * - hyperlinks (OSC 8)
 * Other sequences, including other OSCs (window titles etc.), are dropped
 * rather than shown. Full-screen programs need a real terminal emulator.
 */

/**
 * @typedef {object} Style
 * @property {string} [fg]
 * @property {string} [bg]
 * @property {boolean} [bold]
 * @property {boolean} [dim]
 * @property {boolean} [italic]
 * @property {boolean} [underline]
 * @property {boolean} [inverse]
 * @property {boolean} [strike]
 * @property {string} [link] a hyperlink's URI (OSC 8)
 *
 * @typedef {{text: string, style: Style}} Span
 * @typedef {Span[]} Line
 * @typedef {{chars: string[], styles: Style[]}} Cells
 */

/** @type {Style} */
const PLAIN = Object.freeze({});

/** The 16 standard colors, as CSS variables so themes can override them. */
const BASIC = Array.from({length: 16}, (_, i) => `var(--ansi-${i})`);

/** @param {number} n 0-255 */
function color256(n) {
    if (n < 16) return BASIC[n];
    if (n < 232) {
        const c = n - 16;
        const level = (/** @type {number} */ v) => (v === 0 ? 0 : 55 + v * 40);
        return `rgb(${level(Math.floor(c / 36))}, ${level(Math.floor(c / 6) % 6)}, ${level(c % 6)})`;
    }
    const g = 8 + (n - 232) * 10;
    return `rgb(${g}, ${g}, ${g})`;
}

/**
 * Applies SGR parameters to a style.
 * @param {Style} style
 * @param {number[]} params
 * @returns {Style}
 */
function applySGR(style, params) {
    /** @type {Style} */
    let s = {...style};
    if (params.length === 0) params = [0];
    for (let i = 0; i < params.length; i++) {
        const p = params[i];
        if (p === 0) s = s.link ? {link: s.link} : {}; // a link isn't a style
        else if (p === 1) s.bold = true;
        else if (p === 2) s.dim = true;
        else if (p === 3) s.italic = true;
        else if (p === 4) s.underline = true;
        else if (p === 7) s.inverse = true;
        else if (p === 9) s.strike = true;
        else if (p === 22) { delete s.bold; delete s.dim; }
        else if (p === 23) delete s.italic;
        else if (p === 24) delete s.underline;
        else if (p === 27) delete s.inverse;
        else if (p === 29) delete s.strike;
        else if (p >= 30 && p <= 37) s.fg = BASIC[p - 30];
        else if (p >= 90 && p <= 97) s.fg = BASIC[p - 90 + 8];
        else if (p === 39) delete s.fg;
        else if (p >= 40 && p <= 47) s.bg = BASIC[p - 40];
        else if (p >= 100 && p <= 107) s.bg = BASIC[p - 100 + 8];
        else if (p === 49) delete s.bg;
        else if (p === 38 || p === 48) {
            let color;
            if (params[i + 1] === 5) {
                color = color256(params[i + 2] ?? 0);
                i += 2;
            } else if (params[i + 1] === 2) {
                const [r, g, b] = params.slice(i + 2, i + 5).map((v) => v ?? 0);
                color = `rgb(${r}, ${g}, ${b})`;
                i += 4;
            }
            if (color) s[p === 38 ? "fg" : "bg"] = color;
        }
    }
    return Object.keys(s).length ? s : PLAIN;
}

/** @returns {Cells} */
const emptyLine = () => ({chars: [], styles: []});

/**
 * @param {Cells} cells
 * @returns {Line}
 */
function toSpans({chars, styles}) {
    /** @type {Line} */
    const spans = [];
    for (let k = 0; k < chars.length; k++) {
        const last = spans.at(-1);
        if (last && last.style === styles[k]) last.text += chars[k];
        else spans.push({text: chars[k], style: styles[k]});
    }
    return spans;
}

/** Matches the end of a CSI sequence's parameters and intermediates. */
const CSI_FINAL = /[\x40-\x7e]/g;

export class Renderer {
    /** @param {number} rows how many lines at the end can still change */
    constructor(rows = 24) {
        this.rows = Math.max(1, rows);
        /** @type {Cells[]} the last lines, which can still change */
        this.live = [emptyLine()];
        this.row = 0; // cursor, as an index into this.live
        this.col = 0;
        /** @type {Style} */
        this.style = PLAIN;
        /** @type {Line[]} lines that became final since the last takeFinal() */
        this.final = [];
        /** An escape sequence left unfinished by the previous write. */
        this.pending = "";
    }

    /** @param {string} text */
    write(text) {
        if (this.pending) {
            text = this.pending + text;
            this.pending = "";
        }
        const n = text.length;
        for (let i = 0; i < n; i++) {
            const code = text.charCodeAt(i);
            if (code === 0x1b) {
                const end = this.escape(text, i);
                if (end < 0) {
                    this.pending = text.slice(i);
                    return;
                }
                i = end;
            } else if (code === 0x0d) {
                this.col = 0;
            } else if (code === 0x0a) {
                this.down(1);
                this.col = 0;
            } else if (code === 0x08) {
                this.col = Math.max(0, this.col - 1);
            } else if (code === 0x09) {
                const stop = (Math.floor(this.col / 8) + 1) * 8;
                while (this.col < stop) this.put(" ");
            } else if (code < 0x20 || code === 0x7f) {
                // other control characters: ignore
            } else if (code >= 0xd800 && code <= 0xdbff && i + 1 < n) {
                this.put(text.slice(i, i + 2)); // surrogate pair
                i++;
            } else {
                this.put(text[i]);
            }
        }
    }

    /**
     * Handles the escape sequence starting at text[i].
     * @param {string} text
     * @param {number} i
     * @returns {number} index of its last character, or -1 if unfinished
     */
    escape(text, i) {
        const next = text[i + 1];
        if (next === undefined) return -1;
        if (next === "[") {
            CSI_FINAL.lastIndex = i + 2;
            const m = CSI_FINAL.exec(text);
            if (!m) return -1;
            this.csi(text.slice(i + 2, m.index), m[0]);
            return m.index;
        }
        if (next === "]" || next === "P" || next === "X" || next === "^" || next === "_") {
            // Strings run to BEL or ST (ESC \)
            for (let j = i + 2; j < text.length; j++) {
                let end = -1;
                if (text[j] === "\x07") end = j;
                else if (text[j] === "\x1b") {
                    if (j + 1 >= text.length) return -1;
                    if (text[j + 1] !== "\\") return j - 1; // ESC without \ starts a new sequence
                    end = j + 1;
                }
                if (end < 0) continue;
                if (next === "]") this.osc(text.slice(i + 2, j));
                return end;
            }
            return -1;
        }
        // ESC with intermediates, then a final byte
        let j = i + 1;
        while (j < text.length && text.charCodeAt(j) >= 0x20 && text.charCodeAt(j) <= 0x2f) j++;
        return j < text.length ? j : -1;
    }

    /**
     * Operating system commands: only hyperlinks, "8;params;URI" to start
     * one and "8;;" to end it.
     * @param {string} body
     */
    osc(body) {
        if (!body.startsWith("8;")) return;
        const semi = body.indexOf(";", 2);
        const uri = semi < 0 ? "" : body.slice(semi + 1);
        /** @type {Style} */
        const s = {...this.style};
        if (uri) s.link = uri;
        else delete s.link;
        this.style = Object.keys(s).length ? s : PLAIN;
    }

    /**
     * @param {string} body parameters and intermediates
     * @param {string} final
     */
    csi(body, final) {
        if (/^[<=>?]/.test(body)) return; // private modes
        const nums = body === "" ? [] : body.split(/[;:]/).map((v) => (v === "" ? 0 : Number(v) || 0));
        const n = Math.max(1, nums[0] ?? 1);
        switch (final) {
            case "m": this.style = applySGR(this.style, nums); break;
            case "A": this.row = Math.max(0, this.row - n); break;
            case "B": this.down(n); break;
            case "C": this.col += n; break;
            case "D": this.col = Math.max(0, this.col - n); break;
            case "G": this.col = n - 1; break;
            case "E": this.down(n); this.col = 0; break;
            case "F": this.row = Math.max(0, this.row - n); this.col = 0; break;
            case "K": {
                const line = this.live[this.row];
                const mode = nums[0] ?? 0;
                if (mode === 0) this.truncate(line, this.col);
                else if (mode === 1) for (let k = 0; k <= this.col && k < line.chars.length; k++) line.chars[k] = " ";
                else this.truncate(line, 0);
                break;
            }
            case "J":
                if ((nums[0] ?? 0) === 0) {
                    this.truncate(this.live[this.row], this.col);
                    this.live.length = this.row + 1;
                }
                break;
            // Anything else (absolute positioning, scroll regions...) is for
            // full-screen programs.
        }
    }

    /**
     * @param {Cells} line
     * @param {number} at
     */
    truncate(line, at) {
        if (line.chars.length > at) {
            line.chars.length = at;
            line.styles.length = at;
        }
    }

    /** @param {number} n */
    down(n) {
        this.row += n;
        while (this.live.length <= this.row) this.live.push(emptyLine());
        // Lines that scroll above the live region become final.
        const excess = this.live.length - this.rows;
        if (excess > 0) {
            for (const line of this.live.splice(0, excess)) this.final.push(toSpans(line));
            this.row -= excess;
        }
    }

    /** @param {string} ch */
    put(ch) {
        const line = this.live[this.row];
        while (line.chars.length < this.col) {
            line.chars.push(" ");
            line.styles.push(PLAIN);
        }
        line.chars[this.col] = ch;
        line.styles[this.col] = this.style;
        this.col++;
    }

    /**
     * Returns the lines that became final since the last call.
     * @returns {Line[]}
     */
    takeFinal() {
        const out = this.final;
        this.final = [];
        return out;
    }

    /**
     * Whether the cursor is at the end of the last line, after some text: where
     * the terminal would echo typed input, as after a prompt like "Name: ".
     */
    atPrompt() {
        const line = this.live[this.row];
        return this.row === this.live.length - 1 && line.chars.length > 0 && this.col === line.chars.length;
    }

    /**
     * The lines that can still change. A last line that's empty with the
     * cursor on it (the usual state after a trailing newline) is omitted.
     * @returns {Line[]}
     */
    liveLines() {
        const lines = this.live.map(toSpans);
        if (lines.length > 0 && lines.at(-1)?.length === 0 && this.row === lines.length - 1) lines.pop();
        return lines;
    }
}

/**
 * Renders a complete text at once. Convenient for tests and short output.
 * @param {string} text
 * @returns {Line[]}
 */
export function renderANSI(text) {
    const r = new Renderer(Infinity);
    r.write(text);
    return [...r.takeFinal(), ...r.liveLines()];
}

/** Schemes a link may open: not javascript:, data: and the like. */
const SAFE_SCHEMES = new Set(["http:", "https:", "mailto:", "ftp:"]);

/**
 * What a click on a hyperlink should do: open a web page, ask the server to
 * open a file (a page can't open file:// itself), or nothing.
 * @param {string} uri
 * @returns {{kind: "web" | "file", href: string} | null}
 */
export function linkTarget(uri) {
    try {
        const url = new URL(uri);
        if (SAFE_SCHEMES.has(url.protocol)) return {kind: "web", href: url.href};
        if (url.protocol === "file:") return {kind: "file", href: url.href};
    } catch {
        // not a URL
    }
    return null;
}

/**
 * URLs written as plain text: a scheme and "://", up to a space or a quote.
 * Trailing punctuation that usually ends a sentence or encloses the URL is
 * trimmed by autolink.
 */
const URL_TEXT = /\b(?:https?|ftp|file):\/\/[^\s<>"'`]+/g;

/**
 * Links in a line's text that the program didn't mark (OSC 8), as a
 * terminal's URL detection does: each URL's spans get it as their link.
 * Returns line itself if it has none.
 * @param {Line} line
 * @returns {Line}
 */
export function autolink(line) {
    const text = line.map((s) => s.text).join("");
    if (!text.includes("://")) return line;
    /** @type {{start: number, end: number, uri: string}[]} */
    const found = [];
    for (const m of text.matchAll(URL_TEXT)) {
        const uri = trimURL(m[0]);
        if (uri.length > m[0].indexOf("://") + 3) found.push({start: m.index, end: m.index + uri.length, uri});
    }
    if (!found.length) return line;
    /** @type {Line} */
    const out = [];
    let pos = 0; // of the span in text
    for (const span of line) {
        const end = pos + span.text.length;
        let at = pos;
        for (const f of found) {
            if (f.end <= at || f.start >= end) continue;
            if (span.style.link) break; // the program's own link wins
            if (f.start > at) out.push({text: text.slice(at, f.start), style: span.style});
            const to = Math.min(f.end, end);
            out.push({text: text.slice(Math.max(f.start, at), to), style: {...span.style, link: f.uri}});
            at = to;
        }
        if (at < end) out.push({text: text.slice(at, end), style: span.style});
        pos = end;
    }
    return out;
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

/**
 * CSS for a style, or "" for plain text (a link adds none).
 * @param {Style} s
 */
export function styleToCSS(s) {
    if (s === PLAIN) return "";
    let fg = s.fg;
    let bg = s.bg;
    if (s.inverse) [fg, bg] = [bg ?? "var(--bg)", fg ?? "var(--fg)"];
    const css = [];
    if (fg) css.push(`color:${fg}`);
    if (bg) css.push(`background:${bg}`);
    if (s.bold) css.push("font-weight:bold");
    if (s.dim) css.push("opacity:.6");
    if (s.italic) css.push("font-style:italic");
    const deco = [s.underline && "underline", s.strike && "line-through"].filter(Boolean);
    if (deco.length) css.push(`text-decoration:${deco.join(" ")}`);
    return css.join(";");
}
