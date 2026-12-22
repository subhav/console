/**
 * A console in a browser's tab: it fills the page, with a status bar under
 * it. The browser has the tabs, and the window's own things. (The app's
 * window has its own: app-window.js.)
 */
import {Actions} from "./actions.js";
import {beside, raise, savePlaces, savedPlaces} from "./app.js";
import {Client} from "./client.js";
import {Connection} from "./connection.js";
import {openFile} from "./opening.js";
import {PickerElement} from "./picker.js";
import {Places} from "./places.js";
import {StatusElement} from "./status.js";

/** @param {import("./window.js").ConsoleWindow} win */
export function showPage(win) {
    /** Where its session is, or starts: kept, to attach to again if the page reloads. */
    let [place] = savedPlaces().places;
    /** @param {string} session */
    const keep = (session) => {
        place = {...place, session};
        savePlaces([place], 0);
    };
    const conn = new Connection(() => place);
    const client = new Client(conn, {
        showing: keep,
        close: () => win.close(),
        title: (parts) => win.setTitle([...parts, "Console"].join(" - ")),
        note: (text) => status.note(text),
        openURL: (url) => win.openURL(url),
        openFile(uri) {
            const note = openFile(session, uri, (uri, file) => {
                if (!win.showFile(uri, file)) status.note("Couldn't open a window to show the file");
            });
            if (note) status.note(note);
        },
    });
    const {session, view} = client;
    view.connectingTo = place.to ?? "";
    const status = new StatusElement(session, () => client.modes);
    /** @type {Actions<void>} */
    const actions = new Actions({
        newWindow: {run: () => win.open(beside(place, {dir: session.dir}))},
        detach: {run: () => session.detach(), can: () => session.connected},
        find: {run: () => view.finder.show()},
        stop: {run: () => session.stop(), can: () => Boolean(session.running)},
    });

    // Other windows, sessions and hosts, from the status bar's button.
    const places = new Places(session, () => place, {
        first: () => actions.choices(),
        open: (to) => win.open(to),
        async attach(to) {
            if (await raise(to.session ?? "")) return;
            // In this window, if nothing has been done in it: its shell isn't
            // waited for long, once left. Otherwise, in another.
            if (!client.unused) return win.open(to);
            keep(to.session ?? "");
            location.reload();
        },
        change() {
            status.detached = places.detached;
            status.requestUpdate();
            picker.requestUpdate();
        },
    });
    const picker = new PickerElement("Action, session or host", (typed) => places.choices(typed));
    const showPalette = () => {
        if (picker.open) return picker.hidePopover();
        places.list();
        view.focusInput(); // where the focus goes back to, not to the button
        picker.show();
    };
    status.addEventListener("palette", showPalette);
    view.addEventListener("palette", showPalette);
    view.addEventListener("selected", () => status.requestUpdate());
    view.addEventListener("newwindow", () => actions.run("newWindow", undefined));

    // A new shell, where others may be waiting: the status bar says so.
    conn.addEventListener("update", (e) => {
        const u = /** @type {CustomEvent<import("./protocol").Update>} */ (e).detail;
        if (u.type === "hello" && !u.attached) places.listSessions();
    });

    document.body.append(view, status, picker);
    conn.connect();
}
