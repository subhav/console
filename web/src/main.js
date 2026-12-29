/**
 * Raggedy Console client entry point: puts up what the window it's in calls
 * for, the app's own window or a page in a browser's tab.
 *
 * @license GPL-3.0
 */
import {accentColor, keepAccent} from "./app.js";
import {AppWindow} from "./app-window.js";
import {BrowserTab} from "./browser-tab.js";
import {loadSettings} from "./settings-file.js";
import {showSettings} from "./settings-window.js";
import {consoleWindow, onTold} from "./window.js";

const win = consoleWindow();

// The user's accent color, in place of the console's (see app.css).
/** @param {string} color */
const setAccent = (color) => {
    document.documentElement.classList.toggle("user-accent", Boolean(color));
    document.documentElement.style.setProperty("--user-accent", color);
};
setAccent(accentColor());
onTold("accent", (color) => {
    keepAccent(color);
    setAccent(color);
});

await loadSettings();
if (new URLSearchParams(location.search).has("settings")) showSettings(win);
else (win.app ? new AppWindow(win) : new BrowserTab(win)).start();
