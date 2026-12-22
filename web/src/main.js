/**
 * Raggedy Console client entry point: connects to the server, and puts up
 * the console and its status bar, both drawing one Session.
 *
 * @license GPL-3.0
 */
import {accentColor, keepAccent, raise, saveSession, sessionsAt} from "./app.js";
import {Connection} from "./connection.js";
import {Session} from "./session.js";
import {ConsoleElement} from "./console.js";
import {StatusElement} from "./status.js";
import {consoleWindow} from "./window.js";
import {PickerElement} from "./picker.js";
import {Places} from "./places.js";

const win = consoleWindow();
const conn = new Connection();
/** @type {Session<import("./output.js").OutputView>} */
const session = new Session((r) => conn.send(r), (id, dir) => view.newOutput(id, dir));
const view = new ConsoleElement(session);
view.connectingTo = sessionsAt();
// Modes that change what keys do.
const status = new StatusElement(session, () => [
    ...(session.raw ? ["Reads keys"] : []),
    ...(view.selection.selected ? ["Selection"] : []),
]);

// Other windows, sessions and hosts, from the status bar's button.
const places = new Places(session, {
    open: (place) => win.open(place),
    async attach(id) {
        if (await raise(id)) return;
        // In this window, if nothing has been done in it: its shell isn't
        // waited for long, once left. Otherwise, in another.
        const unused = !session.commandList.length && !view.prompt.state.doc.length;
        if (!unused) return win.open({session: id});
        saveSession(id);
        location.reload();
    },
    detach: () => session.detach(),
    change() {
        status.detached = places.detached;
        status.requestUpdate();
        picker.requestUpdate();
    },
});
const picker = new PickerElement("Session or host", (typed) => places.choices(typed));
const showPlaces = () => {
    if (picker.open) return picker.hidePopover();
    places.listSessions();
    places.listHosts();
    view.focusInput(); // where the focus goes back to, not to the button
    picker.show();
};
status.addEventListener("places", showPlaces);
view.addEventListener("places", showPlaces);

view.addEventListener("selected", () => status.requestUpdate());

conn.addEventListener("open", () => session.setConnected(true));
conn.addEventListener("close", () => {
    session.setConnected(false);
    // The shell exited, or was lost: the session has ended, and there's
    // nothing to reconnect to. Otherwise it keeps trying: before there's a
    // shell, and to attach to it again.
    if (session.ended) conn.stop();
});
conn.addEventListener("update", (e) => {
    const u = /** @type {CustomEvent<import("./protocol").Update>} */ (e).detail;
    if (u.type === "gone" && !session.shellName) {
        // The session this window had, before a reload, has ended: it
        // starts another.
        saveSession("");
        return;
    }
    session.apply(u);
    // A new shell, where others may be waiting: the status bar says so.
    if (u.type === "hello" && !u.attached) places.listSessions();
    // The session to attach to again, if the connection's lost, or the
    // window reloads.
    if (u.type === "hello" || u.type === "gone" || u.type === "closed") {
        saveSession(session.id);
        win.showing(session.id);
    }
    if (u.type === "gone" && session.detaching) win.close();
});

// As a terminal's window does, it closes as its shell exits: on Ctrl-D, or
// at an exit with status 0. Otherwise it stays to show why.
session.on("exited", () => {
    if (session.ending || session.closed === 0) win.close();
});

// A program asked to open a web page: in the user's browser, on this
// machine, wherever the shell runs. The command notes it, with the link.
session.on("browse", ({command, url}) => {
    if (!/^https?:/i.test(url)) return;
    win.openURL(url);
    if (!command) status.note(`Opened ${url}`);
});

// Notes from the server, and from the console's own actions.
session.on("note", (text) => {
    console.warn("server:", text);
    status.note(text);
});
view.addEventListener("newwindow", () => win.open({dir: session.dir}));
view.addEventListener("showfile", (e) => {
    const uri = /** @type {CustomEvent<string>} */ (e).detail;
    if (!win.showFile(uri, session.read(uri))) status.note("Couldn't open a window to show the file");
});
view.addEventListener("note", (e) => status.note(/** @type {CustomEvent<string>} */ (e).detail));

// The title: where commands run, and who has the terminal.
session.on("change", () => {
    if (!session.dir) return;
    const parts = [session.where(true), ...(session.connected ? [session.foreground] : []), "Console"];
    const title = parts.join(" - ");
    if (title !== document.title) win.setTitle(title);
});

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

// The theme's colors, for programs that ask the terminal (to pick light or
// dark colors of their own): now, and as the system goes light or dark.
const setColors = () => {
    const css = getComputedStyle(document.documentElement);
    session.setColors(css.getPropertyValue("--fg").trim(), css.getPropertyValue("--bg").trim());
};
setColors();
matchMedia("(prefers-color-scheme: dark)").addEventListener("change", setColors);

document.body.append(view, status, picker);
conn.connect();
