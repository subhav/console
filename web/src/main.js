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

const conn = new Connection();
/** @type {Session<import("./output.js").OutputView>} */
const session = new Session((r) => conn.send(r), (isShell) => view.newOutput(isShell));
const view = new ConsoleElement(session);
const status = new StatusElement(session);

conn.addEventListener("open", () => session.setConnected(true));
conn.addEventListener("close", () => session.setConnected(false));
conn.addEventListener("update", (e) => session.apply(/** @type {CustomEvent<import("./protocol").Update>} */ (e).detail));

// Notes from the server, and from the console's own actions.
session.on("note", (text) => {
    console.warn("server:", text);
    status.note(text);
});
view.addEventListener("note", (e) => status.note(/** @type {CustomEvent<string>} */ (e).detail));

session.on("change", () => {
    if (session.dir) document.title = `${session.dir.split("/").at(-1) || "/"} - Console`;
});

document.body.append(view, status);
conn.connect();
