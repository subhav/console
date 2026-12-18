/**
 * The window the console is in, and what differs between them: a browser's
 * tab or window; a browser's app window that the app (console) opened,
 * which says goodbye as it goes; or a window of the app's own (console.exe's
 * WebView2), which the page asks things of by message.
 */
import {serverURL} from "./connection.js";

/**
 * @typedef {object} ConsoleWindow
 * @property {(title: string) => void} setTitle
 * @property {() => void} close as the shell exits
 */

/**
 * The window this page is in. Called before connecting, which takes the
 * token out of the URL, and with it what else the app put there.
 * @returns {ConsoleWindow}
 */
export function consoleWindow() {
    /** @type {{postMessage(message: string): void} | undefined} */
    const host = /** @type {any} */ (window).chrome?.webview;
    if (host) return ownWindow(host);
    const params = new URLSearchParams(location.hash.slice(1));
    if (params.has("app")) sessionStorage.setItem("app", "1");
    // Going (closed, reloaded): tell the app, so it doesn't wait for this
    // window to come back. A beacon is what browsers reliably send as a
    // page goes.
    if (sessionStorage.getItem("app")) addEventListener("pagehide", () => navigator.sendBeacon(serverURL("/bye")));
    return {
        setTitle: (title) => (document.title = title),
        // The browser closes only a window the page could have opened: an
        // app window, or a tab with nowhere to go back to.
        close: () => window.close(),
    };
}

/**
 * A window of the app's own, which it asks things of as a browser's
 * page does with window.close() and document.title.
 * @param {{postMessage(message: string): void}} host
 * @returns {ConsoleWindow}
 */
function ownWindow(host) {
    // A web link opens in the user's browser, not in another window of the
    // app's (which WebView2 would open for target=_blank).
    /** @param {MouseEvent} e */
    const openLink = (e) => {
        const a = /** @type {Element} */ (e.target).closest?.("a.link.web");
        if (!(a instanceof HTMLAnchorElement) || (e.button !== 0 && e.button !== 1)) return;
        e.preventDefault();
        host.postMessage(`open:${a.href}`);
    };
    addEventListener("click", openLink, true);
    addEventListener("auxclick", openLink, true);
    return {
        setTitle(title) {
            document.title = title;
            host.postMessage(`title:${title}`);
        },
        close: () => host.postMessage("close"),
    };
}
