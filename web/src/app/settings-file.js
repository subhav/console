/**
 * The user's settings as they are now, from the app's file, settings.json. The user
 * may edit that too, so it's read as the page loads, and again whenever its window
 * gets the focus.
 *
 * Settings go one way: a change is saved (changeSettings), the file is read back, the
 * page is styled by it (settings-look.js), and those that asked to be told are (onSettings).
 */
import {appURL} from "./app.js";
import {onSystem} from "../console/appearance.js";
import {lookLike, useThemeOf} from "./settings-look.js";
import {EXPERIMENTS, SETTINGS, settingsOf} from "./settings.js";

/** @typedef {import("./settings.js").Settings} Settings */

/** The settings, as last read. */
export let settings = settingsOf({}).settings;

/** What's wrong with the file, or the theme, or "". */
export let trouble = "";

/** Those of them that aren't valid in the file, and so are as usual. @type {string[]} */
export let wrong = [];

/** Whether the page is in the user's theme. */
let themed = false;

/** Tells the app's other windows that the settings have changed. */
const otherWindows = new BroadcastChannel("settings");
/** The app's last answer, to tell whether the next is any different. */
let lastAnswer = "{}";
/** The last request. Each waits for the one before. @type {Promise<Response | null>} */
let lastRequest = Promise.resolve(null);
/** @type {Set<() => void>} */
const listeners = new Set();

/** Tells the page that the settings, or what's wrong with them, may have changed. */
function notify() {
    for (const f of listeners) f();
}

/**
 * Reads the settings, and updates the page if they have changed. If they can't be
 * read, they stay as they are, and trouble says why.
 * @param {RequestInit} [save] a request that changes them first
 */
async function read(save) {
    const request = lastRequest = lastRequest.then(() => fetch(appURL("/settings"), save).catch(() => null));
    const response = await request;
    if (request !== lastRequest) return; // a later one has the newer settings
    if (!response) {
        // The app has gone. A console's page says so itself.
        if (save) trouble = "Couldn't save the settings: Raggedy Console isn't running";
        return notify();
    }
    const answer = await response.text();
    if (answer === lastAnswer && !save) return;
    lastAnswer = answer;
    if (response.ok) {
        ({settings, wrong} = settingsOf(JSON.parse(answer)));
        trouble = wrong.length ? `settings.json: invalid value for ${wrong.join(" and ")}` : "";
    } else trouble = answer.trim();
    if (themed) trouble ||= await useThemeOf(settings);
    lookLike(settings);
    notify();
}

/** What of the shell's status is shown in one of the two places. @param {typeof settings.statusIn} place */
export function statusIn(place) {
    return settings.statusIn === place ? settings.status : [];
}

/**
 * Whether a part of the app that's an experiment is on. It can change while a window is open.
 * @param {import("./settings.js").ExperimentPart} part
 */
export function trying(part) {
    return settings.experiments.includes(EXPERIMENTS[part]);
}

/**
 * Reads the settings for the first time, before there's anything to show, and keeps
 * them up to date from then on.
 * @param {boolean} inTheme whether the page is to be in the user's theme
 */
export async function loadSettings(inTheme) {
    themed = inTheme;
    await read();
    if (themed) onSystem(async () => {
        trouble = await useThemeOf(settings);
        notify();
    });
    addEventListener("focus", () => read());
    otherWindows.onmessage = () => read();
}

/** Calls f whenever the settings change, until the function it returns is called. @param {() => void} f */
export function onSettings(f) {
    listeners.add(f);
    return () => void listeners.delete(f);
}

/**
 * Saves changes to the settings, for every window.
 * @param {Partial<Settings>} changes
 */
export async function changeSettings(changes) {
    // The file has only what differs from the default: null takes a setting out.
    const saved = Object.fromEntries(Object.entries(changes).map(([name, value]) => [name, isDefault(name, value) ? null : value]));
    await read({method: "POST", body: JSON.stringify(saved)});
    otherWindows.postMessage(null);
}

/** @param {string} name @param {unknown} value */
function isDefault(name, value) {
    return JSON.stringify(value) === JSON.stringify(SETTINGS[/** @type {keyof Settings} */ (name)].usual);
}
