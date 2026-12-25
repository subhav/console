/**
 * The console's page in VS Code: the console, which VS Code surrounds with
 * its own tab, status bar and commands.
 *
 * @license GPL-3.0
 */
import {appearanceChanged} from "@console/appearance.js";
import {Client} from "@console/client.js";
import {matches, MAC} from "@console/keys.js";
import {Connection, post, save} from "./connection.js";

const conn = new Connection();
const client = new Client(conn, {
    showing: (id) => save({session: id}),
    close() {
        save({session: ""});
        post({type: "close"});
    },
    title: (parts) => post({type: "title", title: parts.join(" - ")}),
    note: (text) => post({type: "note", text}),
    openURL: (url) => post({type: "openURL", url}),
    openFile: (uri) => post({type: "openFile", uri}),
});
const {session, view} = client;

/**
 * VS Code's keys, which it gets while the console has the focus, though the
 * console has a use for them in its own app: they're for windows, files and
 * the workbench. The console's own (^C, find, moving between commands) are
 * those of the text and shell in front of the user.
 */
const VSCODE_KEYS = MAC
    ? ["Mod-n", "Mod-Shift-p", "F1", "Ctrl-Tab", "Ctrl-Shift-Tab", "Ctrl-`"]
    : ["Ctrl-n", "Ctrl-Shift-n", "Ctrl-Shift-p", "Ctrl-Shift-f", "Ctrl-Shift-g", "F1", "Ctrl-Tab", "Ctrl-Shift-Tab", "Ctrl-`"];
/** Those of them that a program reading keys gets, as in a terminal. */
const PROGRAMS_KEYS = ["Ctrl-n"];

view.leaves = (e) => VSCODE_KEYS.some((k) => matches(e, k)) && !(session.raw && PROGRAMS_KEYS.some((k) => matches(e, k)));

// VS Code takes any key it's sent, whether or not the page did something
// with it: so it isn't sent those the console took.
document.addEventListener("keydown", (e) => {
    if (e.defaultPrevented) e.stopPropagation();
});

// The status bar, which VS Code draws.
let shown = "";
const showStatus = () => {
    const {state} = session;
    const status = {
        where: session.short(session.dir),
        shown: session.status,
        modes: client.modes,
        shell: session.shellName,
        problem: "problem" in state && state.problem || (session.ended || state.is === "away" ? "Disconnected" : ""),
    };
    if (JSON.stringify(status) === shown) return;
    shown = JSON.stringify(status);
    post({type: "status", status});
};
session.on("change", () => {
    if (session.dir) save({dir: session.dir});
    showStatus();
});
view.addEventListener("selected", showStatus);

addEventListener("message", (/** @type {MessageEvent<import("../messages.d.ts").ToPage>} */ e) => {
    if (e.data.type === "find") view.finder.show();
    else if (e.data.type === "detach") session.detach();
});

// Whether the console has the focus, for VS Code's keybindings; and once
// it's used: VS Code gives the focus to an editor tab by itself, as the
// palette closes, wherever it was before.
let used = false;
const showFocus = () => {
    used = false;
    post({type: "focus", on: document.hasFocus()});
};
addEventListener("focus", showFocus);
addEventListener("blur", showFocus);
const use = () => {
    if (!used) post({type: "used"});
    used = true;
};
addEventListener("keydown", use, true);
addEventListener("pointerdown", use, true);

// The theme's colors, and the editor's font, are in the page's styles, which
// VS Code changes as they do.
new MutationObserver(appearanceChanged).observe(document.documentElement, {attributes: true, attributeFilter: ["style"]});

document.body.append(view);
showFocus();
conn.connect();
