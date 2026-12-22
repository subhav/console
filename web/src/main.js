/**
 * Raggedy Console client entry point: puts up what the window it's in calls
 * for, the app's own window or a page in a browser's tab.
 *
 * @license GPL-3.0
 */
import {accentColor, keepAccent} from "./app.js";
import {AppWindow} from "./app-window.js";
import {showPage} from "./page.js";
import {consoleWindow} from "./window.js";

const win = consoleWindow();

// The user's accent color, in place of the console's (see app.css).
/** @param {string} color */
const setAccent = (color) => {
    document.documentElement.classList.toggle("user-accent", Boolean(color));
    document.documentElement.style.setProperty("--user-accent", color);
};
setAccent(accentColor());
win.onAccent((color) => {
    keepAccent(color);
    setAccent(color);
});

if (win.app) new AppWindow(win).start();
else showPage(win);
