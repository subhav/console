/**
 * Styled text, as the server sends a command's output: lines of spans, each
 * in a style (see internal/lines).
 *
 * @typedef {object} Style
 * @property {string} [fg] a color: of the 256, by number ("1"), or "#rrggbb"
 * @property {string} [bg]
 * @property {boolean} [bold]
 * @property {boolean} [dim]
 * @property {boolean} [italic]
 * @property {boolean} [underline]
 * @property {boolean} [inverse]
 * @property {boolean} [strike]
 * @property {string} [link] a hyperlink's URI (OSC 8)
 * @property {boolean} [continues] of a line's end: it goes on in the next, as it's very long
 *
 * @typedef {{text: string, style?: Style}} Span no style: plain
 * @typedef {Span[]} Line
 */

/**
 * A color as CSS: the 16 standard ones as CSS variables, so themes can
 * override them.
 * @param {string} c a Style's
 */
function cssColor(c) {
    if (c.startsWith("#")) return c;
    const n = Number(c);
    if (n < 16) return `var(--ansi-${n})`;
    if (n < 232) {
        const level = (/** @type {number} */ v) => (v === 0 ? 0 : 55 + v * 40);
        return `rgb(${level(Math.floor((n - 16) / 36))}, ${level(Math.floor((n - 16) / 6) % 6)}, ${level((n - 16) % 6)})`;
    }
    const g = 8 + (n - 232) * 10;
    return `rgb(${g}, ${g}, ${g})`;
}

/**
 * CSS for a style, or "" for plain text (a link adds none).
 * @param {Style} [s]
 */
export function styleToCSS(s) {
    if (!s) return "";
    let fg = s.fg && cssColor(s.fg);
    let bg = s.bg && cssColor(s.bg);
    if (s.inverse) [fg, bg] = [bg || "var(--bg)", fg || "var(--fg)"];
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
 * A line's text, without its styles.
 * @param {Line} line
 */
export const lineText = (line) => line.map((s) => s.text).join("");

/**
 * Whether a line goes on in the next.
 * @param {Line} line
 */
export const continues = (line) => Boolean(line.at(-1)?.style?.continues);
