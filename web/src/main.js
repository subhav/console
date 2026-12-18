/**
 * Raggedy Console client entry point: connects to the server, and puts up
 * the console and its status bar, both drawing one Session.
 *
 * @license GPL-3.0
 */
import {Connection} from "./connection.js";
import {Session} from "./session.js";
import {ConsoleElement} from "./console.js";
import {StatusElement} from "./status.js";

/**
 * In app mode (-app), the window keeps its place: it moves to where the
 * last one was, if the server says, and reports where it is as that
 * changes. Browsers don't keep an app window's size reliably themselves.
 * Read before connecting, which takes the token out of the URL.
 * @param {(b: {x: number, y: number, width: number, height: number}) => void} report
 */
function keepWindowPlace(report) {
    const params = new URLSearchParams(location.hash.slice(1));
    if (params.has("app")) sessionStorage.setItem("app", "1");
    if (!sessionStorage.getItem("app")) return;
    const [x, y, width, height] = (params.get("window") ?? "").split(",").map(Number);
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
    let last = "";
    let timer = 0;
    const check = () => {
        const b = {x: screenX, y: screenY, width: outerWidth, height: outerHeight};
        const key = JSON.stringify(b);
        if (key === last) return;
        last = key;
        clearTimeout(timer);
        timer = setTimeout(() => report(b), 500);
    };
    last = JSON.stringify({x: screenX, y: screenY, width: outerWidth, height: outerHeight});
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

/**
 * The window of the launcher's own (console.exe's WebView2), if this page is
 * in one: what the page asks of its window goes to the launcher as messages.
 * @type {{postMessage(message: string): void} | undefined}
 */
const host = /** @type {any} */ (window).chrome?.webview;

// A web link opens in the user's browser, not in another window of the
// launcher's (which WebView2 would open for target=_blank).
if (host) {
    /** @param {MouseEvent} e */
    const openLink = (e) => {
        const a = /** @type {Element} */ (e.target).closest?.("a.link.web");
        if (!(a instanceof HTMLAnchorElement) || (e.button !== 0 && e.button !== 1)) return;
        e.preventDefault();
        host.postMessage(`open:${a.href}`);
    };
    addEventListener("click", openLink, true);
    addEventListener("auxclick", openLink, true);
}

/** @param {string} title */
function setTitle(title) {
    document.title = title;
    host?.postMessage(`title:${title}`);
}

const conn = new Connection();
keepWindowPlace((b) => conn.send({type: "window", window: b}));
/** @type {Session<import("./output.js").OutputView>} */
const session = new Session((r) => conn.send(r), (isShell) => view.newOutput(isShell));
const view = new ConsoleElement(session);
const status = new StatusElement(session);

conn.addEventListener("open", () => session.setConnected(true));
conn.addEventListener("close", () => {
    session.setConnected(false);
    if (session.closed !== null) conn.stop(); // the shell exited: nothing to reconnect to
});
conn.addEventListener("update", (e) => session.apply(/** @type {CustomEvent<import("./protocol").Update>} */ (e).detail));

// As a terminal's window does, it closes as its shell exits: on Ctrl-D, or
// at an exit with status 0. Otherwise it stays to show why. The browser
// closes only a window the page could have opened: an app window, or a tab
// with nowhere to go back to.
session.on("exited", () => {
    if (!(session.ending || session.closed === 0)) return;
    if (host) host.postMessage("close");
    else window.close();
});

// Notes from the server, and from the console's own actions.
session.on("note", (text) => {
    console.warn("server:", text);
    status.note(text);
});
view.addEventListener("note", (e) => status.note(/** @type {CustomEvent<string>} */ (e).detail));

session.on("change", () => {
    const title = session.dir ? `${session.dir.split("/").at(-1) || "/"} - Console` : "";
    if (title && title !== document.title) setTitle(title);
});

document.body.append(view, status);
conn.connect();
