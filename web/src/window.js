/**
 * The window the console is in, and what differs between them: a browser's
 * tab or window; an app window of a launcher's (console -app), which keeps
 * its place, and says goodbye as it goes, through the launcher; or a window
 * of the launcher's own (console.exe's WebView2), which keeps its own place,
 * and which the page asks things of by message.
 */
import {serverURL} from "./connection.js";

/**
 * @typedef {object} ConsoleWindow
 * @property {(title: string) => void} setTitle
 * @property {() => void} close as the shell exits
 */

/**
 * The window this page is in. Called before connecting, which takes the
 * token out of the URL, and with it what else the launcher put there.
 * @returns {ConsoleWindow}
 */
export function consoleWindow() {
    /** @type {{postMessage(message: string): void} | undefined} */
    const host = /** @type {any} */ (window).chrome?.webview;
    if (host) return launcherWindow(host);
    const params = new URLSearchParams(location.hash.slice(1));
    if (params.has("app")) sessionStorage.setItem("app", "1");
    if (sessionStorage.getItem("app")) appWindow(params.get("window"));
    return {
        setTitle: (title) => (document.title = title),
        // The browser closes only a window the page could have opened: an
        // app window, or a tab with nowhere to go back to.
        close: () => window.close(),
    };
}

/**
 * A window of the launcher's own, which it asks things of as a browser's
 * page does with window.close() and document.title.
 * @param {{postMessage(message: string): void}} host
 * @returns {ConsoleWindow}
 */
function launcherWindow(host) {
    // A web link opens in the user's browser, not in another window of the
    // launcher's (which WebView2 would open for target=_blank).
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

/**
 * An app window of a launcher's, which lives as long as one is open. It
 * says goodbye as it goes (closed, reloaded), so the launcher doesn't wait
 * for it to come back: a beacon is what browsers reliably send as a page
 * goes. And it keeps its place: it moves to where the last one was (place:
 * x,y,width,height), and tells the launcher where it is as that changes.
 * Browsers don't keep an app window's size reliably themselves.
 * @param {string | null} place
 */
function appWindow(place) {
    addEventListener("pagehide", () => navigator.sendBeacon(serverURL("/bye")));

    const [x, y, width, height] = (place ?? "").split(",").map(Number);
    if (width && height) {
        // The browser keeps a window on screen, so moving a window that is
        // still its first, bigger size can push it up or left. Size it
        // first; and size it again in case the first was too big where it was.
        resizeTo(width, height);
        moveTo(x, y);
        resizeTo(width, height);
    }
    // A window has no event for moving, so it's checked now and then: once
    // a second while it's visible. Hidden (minimized), it can't be moved.
    const bounds = () => JSON.stringify({x: screenX, y: screenY, width: outerWidth, height: outerHeight});
    let last = bounds();
    let timer = 0;
    const check = () => {
        const b = bounds();
        if (b === last) return;
        last = b;
        clearTimeout(timer);
        timer = setTimeout(() => fetch(serverURL("/window"), {method: "POST", body: b}).catch(() => {}), 500);
    };
    addEventListener("resize", check);
    let interval = 0;
    const watch = () => {
        clearInterval(interval);
        interval = 0;
        if (document.visibilityState !== "visible") return;
        check();
        interval = setInterval(check, 1000);
    };
    document.addEventListener("visibilitychange", watch);
    watch();
}
