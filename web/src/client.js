/**
 * A console: a session, what draws it, and its connection to the server,
 * joined. Where it is (a tab of the page, console-tab.js; or an editor's, the VS Code
 * extension's webview) gives it the connection, and does for it what only that
 * place can: see Embedder.
 */
import {Session} from "./session.js";
import {ConsoleElement} from "./console.js";
import {colors, offAppearance, onAppearance} from "./appearance.js";

/**
 * A connection to a server. It dispatches "open", "update" (a CustomEvent,
 * with the Update) and "close"; and keeps trying to connect, until stopped.
 * @typedef {EventTarget & {
 *     send: (r: import("./protocol").Request) => void,
 *     connect: () => void,
 *     stop: () => void,
 * }} Connection
 */

/**
 * What a console asks of what it's embedded in.
 * @typedef {object} Embedder
 * @property {(id: string) => void} showing the session it shows, to attach
 *     to again if that reloads, or "" if none
 * @property {() => void} close as the shell exits, or the session is left
 * @property {(parts: string[]) => void} title what to call it: where
 *     commands run, and what has the terminal
 * @property {(text: string) => void} note says something briefly
 * @property {(url: string) => void} openURL a web page a program opens
 *     (through $BROWSER), in the user's browser
 * @property {(uri: string) => void} openFile a file:// link the user clicked;
 *     its fragment may be a line and column: "#12:5"
 * @property {(text: string) => Promise<void> | void} [copy] to the clipboard, if
 *     that isn't for the page to do
 */

export class Client {
    /**
     * @param {Connection} conn
     * @param {Embedder} embedder
     */
    constructor(conn, embedder) {
        this.conn = conn;
        /** @type {Session<import("./output.js").OutputView>} */
        const session = new Session((r) => conn.send(r), (id, dir) => view.newOutput(id, dir));
        this.session = session;
        const view = new ConsoleElement(session);
        this.view = view;
        if (embedder.copy) view.copyText = embedder.copy;

        conn.addEventListener("open", () => session.setConnected(true));
        conn.addEventListener("close", () => {
            session.setConnected(false);
            // The shell exited, or was lost: the session has ended, and
            // there's nothing to reconnect to. Otherwise it keeps trying:
            // before there's a shell, and to attach to it again.
            if (session.ended) conn.stop();
        });
        conn.addEventListener("update", (e) => {
            const u = /** @type {CustomEvent<import("./protocol").Update>} */ (e).detail;
            // The session there was, before a reload, has ended: it starts
            // another.
            if (u.type === "gone" && session.state.is === "starting") return embedder.showing("");
            session.apply(u);
            if (u.type === "hello" || u.type === "gone" || u.type === "closed") embedder.showing(session.id);
            if (u.type === "gone" && session.leaving === "detach") embedder.close();
        });

        // As a terminal's window does, it closes as its shell exits: on
        // Ctrl-D, or at an exit with status 0. Otherwise it stays to show
        // why.
        session.on("exited", () => {
            const {state, leaving} = session;
            if (leaving === "end" || state.is === "exited" && state.code === 0) embedder.close();
        });
        // The command notes the page it opened, with the link.
        session.on("browse", ({command, url}) => {
            if (!session.active || !/^https?:/i.test(url)) return;
            embedder.openURL(url);
            if (!command) embedder.note(`Opened ${url}`);
        });
        session.on("note", (text) => {
            console.warn("server:", text);
            embedder.note(text);
        });
        view.addEventListener("note", (e) => embedder.note(/** @type {CustomEvent<string>} */ (e).detail));
        view.addEventListener("openfile", (e) => embedder.openFile(/** @type {CustomEvent<string>} */ (e).detail));

        let title = "";
        session.on("change", () => {
            if (!session.dir) return;
            const parts = [session.where(true), session.ready ? session.foreground : ""].filter(Boolean);
            if (parts.join("\n") === title) return;
            title = parts.join("\n");
            embedder.title(parts);
        });

        // For programs that ask the terminal (to pick light or dark colors
        // of their own).
        this.setColors = () => {
            const {fg, bg} = colors();
            session.setColors(fg, bg);
        };
        this.setColors();
        onAppearance(this.setColors);
    }

    /** It's gone, for good, as what it was in goes on without it. */
    dispose() {
        this.conn.stop();
        offAppearance(this.setColors);
        this.view.dispose();
    }

    /** Whether nothing has been done in it, so that nothing's lost if it goes. */
    get unused() {
        return !this.session.commandList.length && !this.view.prompt.state.doc.length;
    }

    /** What changes what keys do, to show: "Reads keys". */
    get modes() {
        return [
            ...(this.session.raw ? ["Reads keys"] : []),
            ...(this.view.selection.selected ? ["Selection"] : []),
        ];
    }
}
