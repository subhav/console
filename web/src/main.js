/**
 * Raggedy Console client entry point: puts up what the window it's in calls
 * for, the app's own window or a page in a browser's tab.
 *
 * @license GPL-3.0
 */
import {BrowserTab} from "./browser-tab.js";
import {consoleWindow} from "./window.js";

const win = consoleWindow();

new BrowserTab(win).start();
