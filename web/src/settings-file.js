/**
 * The user's settings as they are now: from the app's file, settings.json, which
 * the user may edit too. It's read as the page loads, and again whenever the
 * user comes to its window, as they may have come from an editor.
 */
import {appURL} from "./app.js";
import {appearanceChanged, dark, onSystem} from "./appearance.js";
import {EXPERIMENTS, SETTINGS, settingsOf} from "./settings.js";
import {useTheme} from "./themes.js";

/** @typedef {import("./settings.js").Settings} Settings */

/** The settings, as last read. */
export let settings = settingsOf({}).settings;

/** What's wrong with the file, or the theme, or "". */
export let trouble = "";

/** Whether the page is in the theme. */
let themed = false;

/** Tells the app's other windows. */
const others = new BroadcastChannel("settings");
/** What was last read, as it was, to tell whether it has changed. */
let last = "{}";
/** The last that was asked of the app, which come one after another: the answer to one before it is old. */
let asked = Promise.resolve(/** @type {Response | null} */ (null));
/** @type {Set<() => void>} what to call once they change */
const listeners = new Set();

/**
 * Reads the settings, and has the page look as they say. If they can't be
 * read, they stay as they are.
 * @param {RequestInit} [request] what to ask the app, if it's to change them first
 */
async function read(request) {
    const mine = asked = asked.then(() => fetch(appURL("/settings"), request).catch(() => null));
    const r = await mine;
    if (mine !== asked) return;
    if (!r) { // the app has gone, which a console's page says
        if (request) trouble = "Couldn't save the settings: Raggedy Console isn't running";
        return listeners.forEach((f) => f());
    }
    const said = await r.text();
    if (said === last && !request) return;
    last = said;
    if (r.ok) {
        const {settings: now, wrong} = settingsOf(JSON.parse(said));
        settings = now;
        trouble = wrong.length ? `settings.json: invalid value for ${wrong.join(" and ")}` : "";
    } else trouble = said.trim();
    const {style, classList} = document.documentElement;
    style.colorScheme = settings.appearance === "system" ? "" : settings.appearance; // app.css's: either, as the system is
    classList.toggle("always-tab-bar", settings.alwaysShowTabBar);
    classList.toggle("trying-layout", trying("sidebar"));
    if (themed) trouble ||= await theme();
    style.setProperty("--user-mono", settings.font && `"${CSS.escape(settings.font)}", monospace`);
    style.setProperty("--user-mono-size", `${settings.fontSize}px`);
    style.setProperty("--user-line-spacing", String(settings.lineSpacing));
    appearanceChanged();
    for (const f of listeners) f();
}

/** Has the page be in the theme there is for the light, or for the dark. */
const theme = () => useTheme(dark() ? settings.darkTheme : settings.lightTheme, settings.colors, dark());

/** What of the shell's status is shown in one of the two places. @param {typeof settings.statusIn} place */
export function statusIn(place) {
    return settings.statusIn === place ? settings.status : [];
}

/** Whether an experiment that has it is on: now, as they're turned on and off while windows are open. @param {import("./settings.js").Tried} what */
export function trying(what) {
    return Object.entries(EXPERIMENTS).some(([name, has]) => settings.experiments.some((on) => on === name) && has.some((h) => h === what));
}

/**
 * Reads them for the first time, before there's anything to show.
 * @param {boolean} inTheme whether the page is to be in the theme
 */
export async function loadSettings(inTheme) {
    themed = inTheme;
    await read();
    if (themed) onSystem(async () => {
        trouble = await theme();
        for (const f of listeners) f();
    });
    addEventListener("focus", () => read());
    others.onmessage = () => read();
}

/** Calls f whenever they change, till what it returns is called. @param {() => void} f */
export function onSettings(f) {
    listeners.add(f);
    return () => void listeners.delete(f);
}

/**
 * Sets some, in every window, and in the file: it has only those that aren't as usual.
 * @param {Partial<Settings>} changes
 */
export async function changeSettings(changes) {
    /** @param {string} name @param {unknown} value null takes it out */
    const kept = (name, value) => name in SETTINGS && JSON.stringify(value) === JSON.stringify(SETTINGS[/** @type {keyof Settings} */ (name)].usual) ? null : value;
    await read({method: "POST", body: JSON.stringify(changes, kept)});
    others.postMessage(null);
}
