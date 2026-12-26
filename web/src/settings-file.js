/**
 * The user's settings as they are now: from the app's file, settings.json, which
 * the user may edit too. It's read as the page loads, and again whenever the
 * user comes to its window, as they may have come from an editor.
 */
import {appURL} from "./app.js";
import {appearanceChanged} from "./appearance.js";
import {settingsOf} from "./settings.js";

/** @typedef {import("./settings.js").Settings} Settings */

/** The settings, as last read. */
export let settings = settingsOf({}).settings;

/** What's wrong with the file, or "". */
export let trouble = "";

/** Tells the app's other windows. */
const others = new BroadcastChannel("settings");
/** What was last read, as it was, to tell whether it has changed. */
let last = "{}";
/** @type {() => void} */
let changed = () => {};

/**
 * Reads the settings, and has the page look as they say. If they can't be
 * read, they stay as they are.
 * @param {RequestInit} [request] what to ask the app, if it's to change them first
 */
async function read(request) {
    const r = await fetch(appURL("/settings"), request).catch(() => null);
    if (!r) return; // the app has gone, which the page says
    const said = await r.text();
    if (said === last && !request) return;
    last = said;
    if (r.ok) {
        const {settings: now, wrong} = settingsOf(JSON.parse(said));
        settings = now;
        trouble = wrong.length ? `settings.json: ${wrong.join(" and ")} can’t be that` : "";
    } else trouble = said.trim();
    const {style} = document.documentElement;
    style.setProperty("--user-mono", settings.font && `"${CSS.escape(settings.font)}", monospace`);
    style.setProperty("--user-mono-size", `${settings.fontSize}px`);
    appearanceChanged();
    changed();
}

/** Reads them for the first time, before there's anything to show. */
export async function loadSettings() {
    await read();
    addEventListener("focus", () => read());
    others.onmessage = () => read();
}

/** Calls f once they change. @param {() => void} f */
export function onSettings(f) {
    changed = f;
}

/**
 * Sets some, in the file and in every window: null for the usual.
 * @param {{[K in keyof Settings]?: Settings[K] | null}} changes
 */
export async function changeSettings(changes) {
    await read({method: "POST", body: JSON.stringify(changes)});
    others.postMessage(null);
}
