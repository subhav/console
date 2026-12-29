/**
 * The user's settings, in one table, as actions.js has the actions. The app
 * keeps those that aren't as usual in a file, which settings-file.js reads.
 *
 * To add one: name it here, and have what it's about read it, as it draws or
 * in Page.settle. One that VS Code's extension has too goes by the same name
 * there (vscode/package.json).
 */

import {isColor} from "./theme-file.js";

/** What the shell's status may have: session/status.go's. */
const STATUSES = ["git", "jj", "venv", "conda", "nix", "container"];

/**
 * Each setting as it is unless the user sets it, and what it may be.
 * @template T
 * @typedef {object} Setting
 * @property {T} usual
 * @property {(value: unknown) => boolean} valid
 */

/** @template T @param {T} usual @param {(value: any) => boolean} valid @returns {Setting<T>} */
const setting = (usual, valid) => ({usual, valid});

export const SETTINGS = {
    /** The family of the font for commands and their output; "" for the system's. */
    font: setting("", (v) => typeof v === "string"),
    /** Its size, in px, which zooming starts from. */
    fontSize: setting(13, (v) => Number.isInteger(v) && v >= 6 && v <= 48),
    /** The theme's name for the light, and for the dark; "" for none (themes.js). */
    lightTheme: setting("", (v) => typeof v === "string"),
    darkTheme: setting("", (v) => typeof v === "string"),
    /** Colors to have over the theme's, or over ours, by VS Code's names. */
    colors: setting(/** @type {Record<string, string>} */ ({}), (v) => v?.constructor === Object && Object.values(v).every(isColor)),
    /** What's shown of the shell's status. */
    status: setting(STATUSES, (v) => Array.isArray(v) && v.every((name) => STATUSES.includes(name))),
    /** Where it's shown: in the window's bar, or at the right of the prompt. */
    statusIn: setting(/** @type {"bar" | "prompt"} */ ("bar"), (v) => v === "bar" || v === "prompt"),
};

/** @typedef {{[K in keyof typeof SETTINGS]: (typeof SETTINGS)[K]["usual"]}} Settings */

/**
 * What a file sets, with the usual for the rest; and which of them are
 * nothing they may be, and so are as usual.
 * @param {Record<string, unknown>} set
 * @returns {{settings: Settings, wrong: string[]}}
 */
export function settingsOf(set) {
    const names = /** @type {(keyof Settings)[]} */ (Object.keys(SETTINGS));
    const wrong = names.filter((name) => name in set && !SETTINGS[name].valid(set[name]));
    const settings = Object.fromEntries(names.map((name) => [name, name in set && !wrong.includes(name) ? set[name] : SETTINGS[name].usual]));
    return {settings: /** @type {Settings} */ (settings), wrong};
}
