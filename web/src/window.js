/**
 * The window the console is in, and what differs between them: a browser's
 * tab or window; a browser's app window that the app (console) opened,
 * which says goodbye as it goes; or a window of the app's own (console.exe's
 * WebView2), which the page asks things of by message.
 */
import {appURL, inApp, pageURL, placeQuery} from "./app.js";

/**
 * @typedef {object} ConsoleWindow
 * @property {(title: string) => void} setTitle
 * @property {() => void} close as the shell exits
 * @property {(place: import("./app.js").Place) => void} open another
 *     window (or tab), with a shell of its own, or a session there
 * @property {(place: import("./app.js").Place, x: number, y: number) => void} dropAt
 *     has the window whose tabs are at a place on the screen take one, or a
 *     new window there, if it can tell
 * @property {boolean} app whether it's the app's: a browser's app window, or
 *     its own; not a browser's tab, but to work on it
 * @property {(ids: string[]) => void} showing says which sessions it shows
 * @property {(size: number) => void} keepTextSize keeps the size of the
 *     consoles' text, in px, for the next window, if the app can; 0: the usual
 * @property {(items: (import("./menu.js").MenuItem | null)[], at: DOMRect) => Promise<void>} [popup]
 *     shows a menu of the system's, of the button at a place in the page, or
 *     where the user right-clicked, if it has no size; and runs what's
 *     chosen. Until it closes, for the promise to say. A browser has none,
 *     and Windows' own isn't WinUI's
 * @property {(url: string) => void} openURL a web page, in the user's
 *     browser, as a program asked (through $BROWSER), or a link's menu; or an
 *     email address
 * @property {(text: string) => Promise<void> | void} copy to the clipboard,
 *     as a menu asked: which a page can do only as the user clicks in it,
 *     not in a menu of the system's
 */

/**
 * The window this page is in. Called before connecting, which takes the
 * token out of the URL, and with it what else the app put there.
 * @returns {ConsoleWindow}
 */
export function consoleWindow() {
    // Going (closed, reloaded): tell the app, so it doesn't wait for this
    // window to come back. A beacon is what browsers reliably send as a
    // page goes.
    const opened = inApp() === "window"; // by the app
    if (opened) addEventListener("pagehide", () => navigator.sendBeacon(appURL("/bye")));
    return {
        setTitle: (title) => (document.title = title),
        // The browser closes only a window the page could have opened: an
        // app window, or a tab with nowhere to go back to.
        close: () => window.close(),
        app: Boolean(inApp()),
        showing() {},
        keepTextSize() {},
        dropAt(place) {
            this.open(place);
        },
        copy: (text) => navigator.clipboard.writeText(text),
        // The app opens its windows. A tab opens another beside it.
        open(place) {
            if (opened) fetch(appURL("/new"), {method: "POST", body: placeQuery(place)});
            else window.open(pageURL(place), "_blank", "noopener");
        },
        // The app opens it in the default browser: a page can open one only
        // as the user clicks. A tab tries, and the link is there to click.
        openURL(url) {
            if (opened) fetch(appURL("/open"), {method: "POST", body: url});
            else window.open(url, "_blank", "noopener");
        },
    };
}
