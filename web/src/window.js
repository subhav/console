/**
 * The window the console is in, and what differs between them: a browser's
 * tab or window; a browser's app window that the app (console) opened,
 * which says goodbye as it goes; or a window of the app's own (console.exe's
 * WebView2), which the page asks things of by message.
 */
import {appURL, inApp, pageURL, placeOf, placeQuery} from "./app.js";
import {dispatch, nativeKey} from "./keys.js";
import {bindings} from "./keymap.js";
import {menuText} from "./platform.js";

/**
 * @typedef {object} ConsoleWindow
 * @property {(title: string) => void} setTitle
 * @property {() => void} close as the shell exits
 * @property {(place: import("./app.js").Place) => void} open another
 *     window (or tab), with a shell of its own, or a session there
 * @property {(place: import("./app.js").Place, x: number, y: number) => void} dropAt
 *     has the window whose tabs are at a place on the screen take one, or a
 *     new window there, if it can tell
 * @property {(take: (place: import("./app.js").Place) => void) => void} onTake
 *     calls take with a tab another window has let go of here
 * @property {boolean} app whether it's the app's: a browser's app window, or
 *     its own; not a browser's tab, but to work on it
 * @property {(ids: string[]) => void} showing says which sessions it shows
 * @property {(show: (id: string) => void) => void} onShow calls show with a
 *     session the window has, for it to be in front: the user asked for it
 *     in another
 * @property {(size: number) => void} keepTextSize keeps the size of the
 *     consoles' text, in px, for the next window, if the app can; 0: the usual
 * @property {(run: (action: string) => void) => void} onAction calls run
 *     with what's chosen in a menu that's not the page's: a Mac's menu bar
 * @property {(items: (import("./menu.js").MenuItem | null)[], at: DOMRect) => Promise<void>} [popup]
 *     shows a menu of the system's, of the button at a place in the page, or
 *     where the user right-clicked, if it has no size; and runs what's
 *     chosen. Until it closes, for the promise to say. A browser has none,
 *     and Windows' own isn't WinUI's
 * @property {Frame} [frame] what its title bar's buttons do, if it's for the page to draw
 * @property {(url: string) => void} openURL a web page, in the user's
 *     browser, as a program asked (through $BROWSER), or a link's menu; or an
 *     email address
 * @property {(text: string) => Promise<void> | void} copy to the clipboard,
 *     as a menu asked: which a page can do only as the user clicks in it,
 *     not in a menu of the system's
 * @property {(changed: (color: string) => void) => void} onAccent calls
 *     changed with the user's accent color as they choose another, if the
 *     app can tell
 */

/**
 * What the page asks of the window whose title bar it draws.
 * @typedef {object} Frame
 * @property {() => void} minimize
 * @property {() => void} maximize or back from it
 * @property {() => void} close
 * @property {(edge: string) => void} [resize] by an edge or corner ("n",
 *     "ne"), until the button is let go, if it isn't by itself
 * @property {() => void} drag moves it, until the button is let go
 * @property {(click: "double" | "middle" | "right") => void} titleClick
 *     does what such a click of a title bar does here
 * @property {FrameState} state
 * @property {(changed: () => void) => void} onState
 *
 * @typedef {object} FrameState
 * @property {boolean} [maximized]
 * @property {boolean} [fullscreen]
 * @property {boolean} [active] whether it's the one in use, if the page can't tell by its focus
 * @property {number} [theme] which drawing of the user's theme is the latest
 *     (platform/gtk3-theme.css)
 * @property {string} [mono] the family of the user's font for code
 * @property {boolean} [contrast] whether they need more of it
 * @property {boolean} [steady] whether cursors don't blink
 * @property {string} [buttons] the title bar's, as the user has them (see
 *     BUTTONS in title-bar.js)
 */

/**
 * The window this page is in. Called before connecting, which takes the
 * token out of the URL, and with it what else the app put there.
 * @returns {ConsoleWindow}
 */
export function consoleWindow() {
    /** @type {{postMessage(message: string): void} | undefined} */
    const webview2 = /** @type {any} */ (window).chrome?.webview;
    if (webview2) return ownWindow(webview2, {
        resize: (edge) => webview2.postMessage(`wails:resize:${edge}-resize`),
        drag: () => webview2.postMessage("drag"),
    });
    /** @type {{postMessage(message: string): void} | undefined} WebKit's, on Linux or a Mac */
    const webkit = /** @type {any} */ (window).webkit?.messageHandlers?.external;
    if (webkit) return {...ownWindow(webkit, {drag: () => webkit.postMessage("wails:drag")}), popup: popups(webkit)};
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
        onShow() {},
        onTake() {},
        onAction() {},
        keepTextSize() {},
        dropAt(place) {
            this.open(place);
        },
        onAccent() {},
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

/**
 * A window of the app's own, which it asks things of as a browser's
 * page does with window.close() and document.title.
 * @param {{postMessage(message: string): void}} host
 * @param {Pick<Frame, "resize" | "drag">} grip what it takes to move and size it here, as Wails has it
 * @returns {ConsoleWindow}
 */
function ownWindow(host, grip) {
    // Wails runs no script in a page, such as to say the accent color has
    // changed (see onAccent), until its own there says this.
    host.postMessage("wails:runtime:ready");
    // A web link opens in the user's browser, not in another window of the
    // app's (which WebView2 would open for target=_blank).
    /** @param {MouseEvent} e */
    const openLink = (e) => {
        const a = /** @type {Element} */ (e.target).closest?.("a.link.web");
        if (e.defaultPrevented || !(a instanceof HTMLAnchorElement) || (e.button !== 0 && e.button !== 1)) return;
        e.preventDefault();
        host.postMessage(`open:${a.href}`);
    };
    addEventListener("click", openLink);
    addEventListener("auxclick", openLink);
    // The browser's keys, which WebView2 has off, for a key nothing here
    // took.
    addEventListener("keydown", (e) => {
        if (e.defaultPrevented) return;
        dispatch(e, bindings("browser", {
            fullScreen: () => host.postMessage("fullscreen"),
            reload: () => location.reload(),
        }));
    });
    /** @type {Frame} */
    const frame = {
        minimize: () => host.postMessage("minimize"),
        maximize: () => host.postMessage("maximize"),
        titleClick: (click) => host.postMessage(`title-click:${click}`),
        close: () => host.postMessage("close"),
        ...grip,
        state: {},
        onState: (changed) => addEventListener("frame", (e) => {
            Object.assign(frame.state, /** @type {CustomEvent<FrameState>} */ (e).detail);
            changed();
        }),
    };
    return {
        setTitle(title) {
            document.title = title;
            host.postMessage(`title:${title}`);
        },
        close: () => host.postMessage("close"),
        app: true,
        showing: (ids) => host.postMessage(`sessions:${ids.join(",")}`),
        onShow: (show) => addEventListener("show", (e) => show(/** @type {CustomEvent<string>} */ (e).detail)),
        frame,
        dropAt: (place, x, y) => host.postMessage(`drop:${Math.round(x)},${Math.round(y)}:${placeQuery(place)}`),
        keepTextSize: (size) => host.postMessage(`text:${size}`),
        onAction: (run) => addEventListener("action", (e) => run(/** @type {CustomEvent<string>} */ (e).detail)),
        onTake: (take) => addEventListener("take", (e) => take(placeOf(/** @type {CustomEvent<string>} */ (e).detail))),
        open: (place) => host.postMessage(`new:${placeQuery(place)}`),
        onAccent: (changed) => addEventListener("accent", (e) => changed(/** @type {CustomEvent<string>} */ (e).detail)),
        openURL: (url) => host.postMessage(`open:${url}`),
        copy: (text) => host.postMessage(`copy:${text}`),
    };
}

/**
 * The system's menus, which the app shows. It says which item was chosen, if
 * one was, and (null) that it's closed.
 * @param {{postMessage(message: string): void}} host
 * @returns {NonNullable<ConsoleWindow["popup"]>}
 */
function popups(host) {
    /** @type {(import("./menu.js").MenuItem | null)[]} the last one's */
    let shown = [];
    let closed = () => {};
    addEventListener("menu", (e) => {
        const {detail} = /** @type {CustomEvent<number | null>} */ (e);
        if (detail === null) closed();
        else shown[detail]?.run();
    });
    return (items, {x, y, width, height}) => {
        closed(); // the one before, as this takes its place
        shown = items;
        host.postMessage(`menu:${JSON.stringify({
            x, y, width, height,
            items: items.map((item) => item && {
                text: menuText(item.text), key: item.key && nativeKey(item.key), disabled: item.disabled, checked: item.checked,
            }),
        })}`);
        return new Promise((resolve) => (closed = resolve));
    };
}
