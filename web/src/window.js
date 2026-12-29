/**
 * The window the console is in, and what differs between them: a browser's
 * tab or window; a browser's app window that the app (console) opened,
 * which says goodbye as it goes; or a window of the app's own (console.exe's
 * WebView2), which the page asks things of by message.
 */
import {appURL, inApp, pageURL, placeQuery} from "./app.js";
import {dispatch, nativeKey} from "./keys.js";
import {bindings} from "./keymap.js";
import {MAC} from "./keys.js";
import {menuText} from "./platform.js";
import {tabPicture} from "./tab-picture.js";

/**
 * @typedef {object} ConsoleWindow
 * @property {(title: string) => void} setTitle
 * @property {() => void} close as the shell exits
 * @property {(place: import("./app.js").Place) => void} open another
 *     window (or tab), with a shell of its own, or a session there
 * @property {(tab: Carried | null) => void} carry says where a tab dragged
 *     out of the strip is, for the window whose tabs are there to show it; null: it's
 *     back. Dropped, that window takes it, or a new one there, if the app can tell
 * @property {(tab: HTMLElement, width: number, held: {x: number, y: number}) => Promise<void>} [picture]
 *     gives the app a picture of a tab, to draw it where it's apart, if it
 *     can; until it has it
 * @property {boolean} [drags] the app drags a tab with that itself, once it's
 *     out of the strip, and says where it is (Told.dragged)
 * @property {() => void} openSettings opens their window, or brings it to the front
 * @property {(by: number) => void} grow has it be that much taller, in px, or shorter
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
 * @property {Frame} [frame] what its title bar's buttons do, if it's for the page to draw
 * @property {(url: string) => void} openURL a web page, in the user's
 *     browser, as a program asked (through $BROWSER), or a link's menu; or an
 *     email address
 * @property {(text: string) => Promise<void> | void} copy to the clipboard,
 *     as a menu asked: which a page can do only as the user clicks in it,
 *     not in a menu of the system's
 */

/**
 * @typedef {object} Carried
 * @property {import("./app.js").Place} place
 * @property {string} label
 * @property {number} x the pointer, from the window's corner
 * @property {number} y
 * @property {{x: number, y: number}} held and from the tab's
 * @property {boolean} [apart] it's for the app to draw: some of it is outside the window, or the app drags it
 * @property {boolean} [dropped]
 */

/** @typedef {{x: number, y: number, held: {x: number, y: number}, label: string, place: string}} Offer as Carried, in the window that's told */

/** @typedef {{x: number, y: number, end: "" | "dropped" | "canceled"}} Dragged where in the window the pointer has it, or far outside */

/**
 * What the app tells the page of a window of its own, as events.
 * @typedef {object} Told
 * @property {string} show a session here, asked for in another window
 * @property {Offer | null} offer a tab of
 *     another window's is dragged over the tabs here; null: no more
 * @property {number} pictured the app has that picture of a tab
 * @property {Dragged | null} dragged the app drags a tab from here, itself, from
 *     now on (null), and where it is
 * @property {string} take a tab another window has let go of here (see placeOf)
 * @property {import("./actions.js").ActionName} action chosen in a Mac's menu bar
 * @property {string} accent the color, as the user chooses another
 * @property {FrameState} frame what has changed
 * @property {number | null} menu which item was chosen in one of the system's
 *     (popup); null as it closes
 */

/** Calls f with each of a kind. @template {keyof Told} K @param {K} what @param {(detail: Told[K]) => void} f */
export function onTold(what, f) {
    addEventListener(what, (e) => f(/** @type {CustomEvent<Told[K]>} */ (e).detail));
}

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

/** @typedef {{postMessage(message: string): void}} App what takes the page's messages to it */

/**
 * The window this page is in. Called before connecting, which takes the
 * token out of the URL, and with it what else the app put there.
 * @returns {ConsoleWindow}
 */
export function consoleWindow() {
    /** @type {App | undefined} */
    const webview2 = /** @type {any} */ (window).chrome?.webview;
    if (webview2) return {...ownWindow(webview2, {
        resize: (edge) => webview2.postMessage(`wails:resize:${edge}-resize`),
        drag: () => webview2.postMessage("drag"),
    }), picture: pictures(webview2)};
    /** @type {App | undefined} WebKit's, on Linux or a Mac */
    const webkit = /** @type {any} */ (window).webkit?.messageHandlers?.external;
    if (webkit) return {...ownWindow(webkit, {drag: () => webkit.postMessage("wails:drag")}), popup: popups(webkit), ...MAC ? {} : {picture: pictures(webkit), drags: true}};
    const opened = inApp() === "window"; // by the app
    return {
        setTitle: (title) => (document.title = title),
        // The browser closes only a window the page could have opened: an
        // app window, or a tab with nowhere to go back to.
        close: () => window.close(),
        app: Boolean(inApp()),
        showing() {},
        keepTextSize() {},
        carry(tab) {
            if (tab?.dropped) this.open(tab.place);
        },
        copy: (text) => navigator.clipboard.writeText(text),
        // The app opens its windows. A tab opens another beside it.
        open(place) {
            if (opened) fetch(appURL("/new"), {method: "POST", body: placeQuery(place)});
            else window.open(pageURL(place), "_blank", "noopener");
        },
        // As this page opens it, it has what this one was launched with. Named, a page has one.
        openSettings: () => window.open("?settings", "settings", "popup,width=520,height=640")?.focus(),
        grow: (by) => window.resizeBy(0, by),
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
 * @param {App} app
 * @param {Pick<Frame, "resize" | "drag">} grip what it takes to move and size it here, as Wails has it
 * @returns {ConsoleWindow}
 */
function ownWindow(app, grip) {
    // Wails runs no script in a page, such as to tell it something (see
    // Told), until its own there says this.
    app.postMessage("wails:runtime:ready");
    // A web link opens in the user's browser, not in another window of the
    // app's (which WebView2 would open for target=_blank).
    /** @param {MouseEvent} e */
    const openLink = (e) => {
        const a = /** @type {Element} */ (e.target).closest?.("a.link.web");
        if (e.defaultPrevented || !(a instanceof HTMLAnchorElement) || (e.button !== 0 && e.button !== 1)) return;
        e.preventDefault();
        app.postMessage(`open:${a.href}`);
    };
    addEventListener("click", openLink);
    addEventListener("auxclick", openLink);
    // The browser's keys, which WebView2 has off, for a key nothing here
    // took.
    addEventListener("keydown", (e) => {
        if (e.defaultPrevented) return;
        dispatch(e, bindings("browser", {
            fullScreen: () => app.postMessage("fullscreen"),
            reload: () => location.reload(),
        }));
    });
    /** @type {Frame} */
    const frame = {
        minimize: () => app.postMessage("minimize"),
        maximize: () => app.postMessage("maximize"),
        titleClick: (click) => app.postMessage(`title-click:${click}`),
        close: () => app.postMessage("close"),
        ...grip,
        state: {},
        onState: (changed) => onTold("frame", (state) => {
            Object.assign(frame.state, state);
            changed();
        }),
    };
    let carries = 0; // they may not arrive in order
    return {
        setTitle(title) {
            document.title = title;
            app.postMessage(`title:${title}`);
        },
        close: () => app.postMessage("close"),
        app: true,
        showing: (ids) => app.postMessage(`sessions:${ids.join(",")}`),
        frame,
        carry(tab) {
            carries++;
            const {x = 0, y = 0, held, label, place, apart = false, dropped = false} = tab ?? {};
            app.postMessage(`carry:${JSON.stringify(place
                ? {n: carries, out: true, apart, dropped, ...rounded({x, y}), held: held && rounded(held), label, place: placeQuery(place)}
                : {n: carries})}`);
        },
        keepTextSize: (size) => app.postMessage(`text:${size}`),
        open: (place) => app.postMessage(`new:${placeQuery(place)}`),
        openSettings: () => app.postMessage("settings"),
        grow: (by) => app.postMessage(`grow:${Math.round(by)}`),
        openURL: (url) => app.postMessage(`open:${url}`),
        copy: (text) => app.postMessage(`copy:${text}`),
    };
}

/** @param {{x: number, y: number}} at */
const rounded = ({x, y}) => ({x: Math.round(x), y: Math.round(y)});

/**
 * Pictures of tabs, which the app has follow the pointer.
 * @param {App} app
 * @returns {NonNullable<ConsoleWindow["picture"]>}
 */
function pictures(app) {
    let last = 0;
    let has = () => {};
    onTold("pictured", (n) => n === last && has());
    return async (tab, width, held) => {
        const n = ++last;
        const {png, left, top} = await tabPicture(tab, width);
        if (n !== last) return new Promise(() => {}); // another is dragged already
        /** @type {Promise<void>} */
        const there = new Promise((resolve) => (has = resolve));
        const at = rounded({x: (left + held.x) * devicePixelRatio, y: (top + held.y) * devicePixelRatio});
        app.postMessage(`picture:${JSON.stringify({n, png, ...at, scale: devicePixelRatio})}`);
        return there;
    };
}

/**
 * The system's menus, which the app shows.
 * @param {App} app
 * @returns {NonNullable<ConsoleWindow["popup"]>}
 */
function popups(app) {
    /** @type {(import("./menu.js").MenuItem | null)[]} the last one's */
    let shown = [];
    let closed = () => {};
    onTold("menu", (chosen) => {
        if (chosen === null) closed();
        else shown[chosen]?.run();
    });
    return (items, {x, y, width, height}) => {
        closed(); // the one before, as this takes its place
        shown = items;
        app.postMessage(`menu:${JSON.stringify({
            x, y, width, height,
            items: items.map((item) => item && {
                text: menuText(item.text), key: item.key && nativeKey(item.key), disabled: item.disabled, checked: item.checked,
            }),
        })}`);
        return new Promise((resolve) => (closed = resolve));
    };
}
