/**
 * A theme's file, which is one of VS Code's: its colors by name, and those of
 * syntax by TextMate's scopes; and what the style sheets have of it: the first as
 * --color-editor-background and so on (app.css).
 */

/**
 * @typedef {object} Theme
 * @property {Record<string, unknown>} [colors]
 * @property {{scope?: string | string[], settings?: {foreground?: string}}[]} [tokenColors]
 */

/** What's a color in a theme, and in the settings: #rgb or #rrggbb, or with alpha. @param {unknown} v */
export const isColor = (v) => typeof v === "string" && /^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(v);

/** The scope that each of app.css's colors of syntax is for. */
const SCOPES = {
    keyword: "keyword.control.shell", atom: "constant.language", number: "constant.numeric",
    string: "string.quoted.double.shell", string2: "string.regexp", def: "entity.name.function.shell",
    local: "variable.other.normal.shell", special: "support.function.builtin.shell", type: "entity.name.type",
    meta: "punctuation.definition", comment: "comment.line.number-sign.shell", invalid: "invalid.illegal",
};

/**
 * A theme's file: JSON, but with comments, and commas at the ends of lists.
 * @param {string} text
 * @returns {Theme}
 */
export function parseTheme(text) {
    const string = /"(?:\\.|[^"\\])*"/.source;
    const without = (/** @type {string} */ s, /** @type {string} */ what) => s.replace(new RegExp(`${string}|${what}`, "g"), (m) => m.startsWith('"') ? m : "");
    return JSON.parse(without(without(text, String.raw`//.*|/\*[^]*?\*/`), String.raw`,(?=\s*[}\]])`));
}

/**
 * The style sheet's variables for a theme, with the user's own colors over it.
 * @param {Theme} theme
 * @param {Record<string, string>} [own]
 * @returns {Record<string, string>}
 */
export function variablesOf({colors = {}, tokenColors}, own = {}) {
    const variables = Object.entries({...colors, ...own}).filter(([, value]) => isColor(value))
        .map(([name, value]) => [`--color-${name.replaceAll(".", "-")}`, value]);
    if (Array.isArray(tokenColors)) {
        for (const [name, scope] of Object.entries(SCOPES)) variables.push([`--syn-${name}`, colorOf(scope, tokenColors) ?? "var(--fg)"]);
    }
    return Object.fromEntries(variables);
}

/**
 * The color of a scope: by the rule for the most of it, and the last of those.
 * @param {string} scope
 * @param {NonNullable<Theme["tokenColors"]>} rules
 */
function colorOf(scope, rules) {
    let best = "", color;
    for (const {scope: of = [], settings} of rules) {
        if (!isColor(settings?.foreground)) continue;
        for (const name of [of].flat().flatMap((s) => s.split(",")).map((s) => s.trim())) {
            if (`${scope}.`.startsWith(`${name}.`) && name.length >= best.length) [best, color] = [name, settings?.foreground];
        }
    }
    return color;
}
