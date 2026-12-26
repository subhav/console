/**
 * Raggedy Console client entry point: puts up a console.
 *
 * @license GPL-3.0
 */
import {savedPlaces, savePlaces} from "./app.js";
import {Client} from "./client.js";
import {Connection} from "./connection.js";

let [place] = savedPlaces().places;
const conn = new Connection(() => place);
const client = new Client(conn, {
    showing(session) {
        place = {...place, session};
        savePlaces([place], 0);
    },
    close: () => window.close(),
    title: (parts) => (document.title = [...parts, "Console"].join(" - ")),
    note() {},
    openURL: (url) => window.open(url, "_blank", "noopener"),
    openFile() {},
});
document.body.append(client.view);
conn.connect();
