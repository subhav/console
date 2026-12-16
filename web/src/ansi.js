/**
 * Renders terminal output (text with ANSI escape sequences) into styled lines.
 *
 * This deliberately supports only what line-oriented programs use:
 * - SGR colors and styles (16, 256 and 24-bit colors)
 * - carriage return and backspace (progress bars, spinners)
 * - cursor up/down/left/right/column within the output (multi-line progress)
 * - erase in line / erase below
 * Other sequences, including OSC (window titles etc.), are dropped rather
 * than shown. Full-screen programs will get a real terminal emulator.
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
 *
 * @typedef {{text: string, style: Style}} Span
 * @typedef {Span[]} Line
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
        if (p === 0) s = {};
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

/**
 * @param {string} text
 * @returns {Line[]}
 */
export function renderANSI(text) {
    /** @type {{chars: string[], styles: Style[]}[]} */
    const lines = [{chars: [], styles: []}];
    let row = 0;
    let col = 0;
    /** @type {Style} */
    let style = PLAIN;

    const line = () => {
        while (lines.length <= row) lines.push({chars: [], styles: []});
        return lines[row];
    };
    /** @param {string} ch */
    const put = (ch) => {
        const l = line();
        while (l.chars.length < col) {
            l.chars.push(" ");
            l.styles.push(PLAIN);
        }
        l.chars[col] = ch;
        l.styles[col] = style;
        col++;
    };

    const chars = Array.from(text); // by code point
    for (let i = 0; i < chars.length; i++) {
        const ch = chars[i];
        if (ch === "\x1b") {
            const next = chars[i + 1];
            if (next === "[") {
                // CSI: parameters, intermediates, final byte
                let j = i + 2;
                let body = "";
                while (j < chars.length && !/[\x40-\x7e]/.test(chars[j])) body += chars[j++];
                const final = chars[j];
                i = j;
                if (body.startsWith("?") || body.startsWith(">")) continue; // private modes
                const nums = body === "" ? [] : body.split(/[;:]/).map((v) => (v === "" ? 0 : Number(v)));
                const n = Math.max(1, nums[0] ?? 1);
                switch (final) {
                    case "m": style = applySGR(style, nums); break;
                    case "A": row = Math.max(0, row - n); break;
                    case "B": row += n; line(); break;
                    case "C": col += n; break;
                    case "D": col = Math.max(0, col - n); break;
                    case "G": col = n - 1; break;
                    case "E": row += n; col = 0; line(); break;
                    case "F": row = Math.max(0, row - n); col = 0; break;
                    case "K": {
                        const l = line();
                        const mode = nums[0] ?? 0;
                        if (mode === 0) { l.chars.length = Math.min(l.chars.length, col); l.styles.length = l.chars.length; }
                        else if (mode === 1) for (let k = 0; k <= col && k < l.chars.length; k++) l.chars[k] = " ";
                        else { l.chars = []; l.styles = []; }
                        break;
                    }
                    case "J": {
                        if ((nums[0] ?? 0) === 0) {
                            const l = line();
                            l.chars.length = Math.min(l.chars.length, col);
                            l.styles.length = l.chars.length;
                            lines.length = row + 1;
                        }
                        break;
                    }
                    // Anything else (absolute positioning, scroll regions...)
                    // is for full-screen programs.
                }
            } else if (next === "]" || next === "P" || next === "_" || next === "^") {
                // OSC/DCS/APC/PM strings run to BEL or ST (ESC \)
                let j = i + 2;
                while (j < chars.length && chars[j] !== "\x07" && !(chars[j] === "\x1b" && chars[j + 1] === "\\")) j++;
                i = chars[j] === "\x1b" ? j + 1 : j;
            } else {
                i++; // two-character escape
            }
        } else if (ch === "\r") {
            col = 0;
        } else if (ch === "\n") {
            row++;
            col = 0;
            line();
        } else if (ch === "\b") {
            col = Math.max(0, col - 1);
        } else if (ch === "\t") {
            const stop = (Math.floor(col / 8) + 1) * 8;
            while (col < stop) put(" ");
        } else if (ch < " " || ch === "\x7f") {
            // other control characters: ignore
        } else {
            put(ch);
        }
    }

    // Collapse runs of characters with the same style into spans.
    return lines.map(({chars, styles}) => {
        /** @type {Line} */
        const spans = [];
        for (let k = 0; k < chars.length; k++) {
            const last = spans.at(-1);
            if (last && last.style === styles[k]) last.text += chars[k];
            else spans.push({text: chars[k], style: styles[k]});
        }
        return spans;
    });
}

/**
 * CSS for a style, or "" for plain text.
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
