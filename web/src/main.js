/**
 * Raggedy Console client entry point: connects to the server, and puts up
 * the console and its status bar, both drawing one Session.
 *
 * @license GPL-3.0
 */
import {accentColor, keepAccent, raise, saveSession, sessionsAt} from "./app.js";
import {Client} from "./client.js";
import {Connection} from "./connection.js";
import {StatusElement} from "./status.js";
import {consoleWindow} from "./window.js";
import {PickerElement} from "./picker.js";
import {Places} from "./places.js";

const win = consoleWindow();
const conn = new Connection();
const client = new Client(conn, {
    // The session to attach to again, if the connection's lost, or the
    // window reloads.
    showing(id) {
        saveSession(id);
        win.showing(id);
    },
    close: () => win.close(),
    title: (parts) => win.setTitle([...parts, "Console"].join(" - ")),
    note: (text) => status.note(text),
    openURL: (url) => win.openURL(url),
    // By the server, on the user's desktop; or shown here, where the
    // server's isn't the user's, as over ssh.
    openFile(uri) {
        if (!session.desktop) {
            if (!win.showFile(uri, session.read(uri))) status.note("Couldn't open a window to show the file");
            return;
        }
        session.send({type: "open", uri});
        const {pathname, hash} = new URL(uri);
        const name = decodeURIComponent(pathname.split("/").filter(Boolean).at(-1) ?? pathname);
        status.note(`Opening ${name}${hash ? `:${hash.slice(1)}` : ""}…`);
    },
});
const {session, view} = client;
view.connectingTo = sessionsAt();
const status = new StatusElement(session, () => client.modes);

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
view.addEventListener("newwindow", () => win.open({dir: session.dir}));

// A new shell, where others may be waiting: the status bar says so.
conn.addEventListener("update", (e) => {
    const u = /** @type {CustomEvent<import("./protocol").Update>} */ (e).detail;
    if (u.type === "hello" && !u.attached) places.listSessions();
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

document.body.append(view, status, picker);
conn.connect();
