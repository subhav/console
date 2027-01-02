/**
 * The user's settings, in one table, as actions.js has the actions. The app
 * keeps those that aren't as usual in a file, which settings-file.js reads.
 *
 * To add one: name it here, and have what it's about read it, as it draws or
 * in Page.settle. One that VS Code's extension has too goes by the same name
 * there (vscode/package.json).
 */

import {conventions} from "../ui/platform.js";
import {isColor} from "./theme-file.js";

/** What the shell's status may have: session/status.go's. */
const STATUSES = ["git", "jj", "venv", "conda", "nix", "container"];

/**
 * The parts of the app that are experiments, and which experiment turns each on, by its name
 * in settings.json. Code checks for a part, as in trying("sidebar"), so that a part can be kept,
 * or moved to another experiment, without changing that code.
 */
export const EXPERIMENTS = /** @type {const} */ ({sidebar: "layout", panes: "layout", agents: "agents", phones: "phone", nativeColors: "srgb", manual: "manual"});

/** @typedef {keyof typeof EXPERIMENTS} ExperimentPart */
/** @typedef {(typeof EXPERIMENTS)[ExperimentPart]} Experiment */

/** The colors a host can have, to know it by (window.css has what each is). */
export const HOST_COLORS = ["red", "orange", "yellow", "green", "blue", "purple"];

/**
 * An address saved with a name (shortcuts.js; and shortcuts.go).
 * @typedef {object} Shortcut
 * @property {string} name
 * @property {string} [host] what the app calls it, as a Place has it in to; not said if it has no name
 * @property {string} folder with home as ~
 * @property {string} [shell] if not the usual there
 * @property {string} [run] a command to start with
 */

/** @param {any} v @returns {boolean} */
const isShortcut = (v) => v?.constructor === Object && Boolean(v.name) && Boolean(v.folder) && [v.name, v.host ?? "", v.folder, v.shell ?? "", v.run ?? ""].every((s) => typeof s === "string");

/** @param {any} v @param {number} min @param {number} max */
const within = (v, min, max) => Number.isFinite(v) && v >= min && v <= max;

/** @param {any[]} these */
const oneOf = (...these) => (/** @type {unknown} */ v) => these.includes(v);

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
    fontSize: setting(13, (v) => Number.isInteger(v) && within(v, 6, 48)),
    /** How far apart lines are, in sizes of the font; but a full-screen program's touch. */
    lineSpacing: setting(1.45, (v) => within(v, 1, 3)),
    /** Whether it's light or dark: the app reads this too (app/settings.go), as the ones it's said of below. */
    appearance: setting(/** @type {"system" | "light" | "dark"} */ ("system"), oneOf("system", "light", "dark")),
    /** The theme's name for the light, and for the dark; "" for none (themes.js). */
    lightTheme: setting("", (v) => typeof v === "string"),
    darkTheme: setting("", (v) => typeof v === "string"),
    /** Colors to have over the theme's, or over ours, by VS Code's names. */
    colors: setting(/** @type {Record<string, string>} */ ({}), (v) => v?.constructor === Object && Object.values(v).every(isColor)),
    /** Whether a solid title bar is tinted with the accent color, on Windows (conventions.accentTitleBar). */
    accentTitleBar: setting(false, (v) => typeof v === "boolean"),
    /** What's shown of the shell's status. */
    status: setting(STATUSES, (v) => Array.isArray(v) && v.every((name) => STATUSES.includes(name))),
    /** Where it's shown: in the window's bar, or at the right of the prompt. */
    statusIn: setting(/** @type {"bar" | "prompt"} */ ("bar"), oneOf("bar", "prompt")),
    /** Whether a window with one tab has the tab bar too. */
    alwaysShowTabBar: setting(conventions.tabBarForOne, (v) => typeof v === "boolean"),
    /** What a click on a file in output opens it in; "" for what suits it (opening.js). */
    openFiles: setting(/** @type {"" | import("../console/opening.js").Opener} */ (""), oneOf("", "app", "editor", "panel")),
    /** The color of each host that has one, by what the app calls it. */
    hostColors: setting(/** @type {Record<string, string>} */ ({}), (v) => v?.constructor === Object && Object.values(v).every((color) => HOST_COLORS.includes(color))),
    /** Which experiments are on; it may name some that are no more. */
    experiments: setting(/** @type {Experiment[]} */ ([]), (v) => Array.isArray(v) && v.every((name) => typeof name === "string")),

    /*
     * These are the app's to go by, which checks them as well (parseAppSettings, in app/settings.go). The last two aren't in the settings' window.
     */

    /** Those the user has saved, which console -shortcut opens too. */
    shortcuts: setting(/** @type {Shortcut[]} */ ([]), (v) => Array.isArray(v) && v.every(isShortcut)),
    /** The host that new windows open on, by the name the app has for it (Place.to); "" for this computer, and on Windows, WSL's default. */
    host: setting("", (v) => typeof v === "string" && !/^-|\s/.test(v)),
    /** Whose sessions go on once their window has closed: other hosts', or all. */
    keepSessions: setting(/** @type {"never" | "remote" | "always"} */ ("never"), oneOf("never", "remote", "always")),
    /** The https address that phones use the console at (phones.js); "" for none. */
    phoneAddress: setting("", (v) => typeof v === "string"),
    /** The shell for new sessions, by name or path, on the hosts that have it; or several, for the first a host has; "" for the user's there. */
    shell: setting(/** @type {string | string[]} */ (""), (v) => [v].flat().every((name) => typeof name === "string")),
    /** The folder new windows start in; "" for home. */
    folder: setting("", (v) => typeof v === "string"),
    /** About how much output a session keeps, in MB. */
    keepOutput: setting(64, (v) => Number.isInteger(v) && within(v, 1, 4096)),
    /** How long a closed tab can be reopened, in minutes. */
    keepClosed: setting(1, (v) => Number.isInteger(v) && within(v, 1, 1440)),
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
