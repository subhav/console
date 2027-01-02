/**
 * The themes there are, and the page in one. The style sheets have a theme's
 * colors over their own (theme-file.js): any that it lacks is as with none.
 */
import {appURL} from "./app.js";
import {appearanceChanged, hex} from "../console/appearance.js";
import {isColor, parseTheme, variablesOf} from "./theme-file.js";

/** @typedef {import("./theme-file.js").Theme} Theme */

/** The names of those there are. @returns {Promise<string[]>} */
async function listThemes() {
    const r = await fetch(appURL("/themes")).catch(() => null);
    return r?.ok ? r.json() : [];
}

/** @param {string} name */
async function readTheme(name) {
    const r = await fetch(appURL(`/themes/${encodeURIComponent(name)}`)).catch(() => null);
    if (!r?.ok) throw new Error(r ? (await r.text()).trim() : "Raggedy Console isn't running");
    return parseTheme(await r.text());
}

/** Whether a theme is for the dark: its background is. @param {Theme} theme */
function isDark({colors}) {
    const background = colors?.["editor.background"];
    if (!isColor(background)) return false;
    const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex(String(background)).slice(i, i + 2), 16));
    return r * 0.299 + g * 0.587 + b * 0.114 < 128;
}

/** The names of the themes there are for the light, and for the dark. */
export async function themesByLight() {
    /** @type {{light: string[], dark: string[]}} */
    const by = {light: [], dark: []};
    for (const name of await listThemes()) {
        const theme = await readTheme(name).catch(() => null); // one that can't be read isn't one to choose
        if (theme) by[isDark(theme) ? "dark" : "light"].push(name);
    }
    return by;
}

/** The page's sheet for the theme, over the others. */
const sheet = new CSSStyleSheet();

/**
 * Has the page be in a theme.
 * @param {string} name "" for none
 * @param {Record<string, string>} own colors of the user's, over it
 * @param {boolean} dark whether the page is dark
 * @returns {Promise<string>} what's wrong with it, or ""
 */
export async function useTheme(name, own, dark) {
    let theme = {}, wrong = "";
    try {
        if (name) {
            const read = await readTheme(name);
            if (isDark(read) === dark) theme = read;
            else wrong = `${name} is a ${dark ? "light" : "dark"} theme`;
        }
    } catch (err) {
        wrong = `Couldn't read the theme ${name}: ${/** @type {Error} */ (err).message}`;
    }
    const variables = Object.entries(variablesOf(theme, own));
    sheet.replaceSync(`:root { ${variables.map(([k, v]) => `${CSS.escape(k)}: ${v};`).join(" ")} }`);
    if (!document.adoptedStyleSheets.includes(sheet)) document.adoptedStyleSheets.push(sheet);
    document.documentElement.classList.toggle("themed", variables.length > 0);
    appearanceChanged();
    return wrong;
}
