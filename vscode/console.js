/**
 * A console in VS Code: its page, in the panel or an editor tab, and the
 * server that the page has the extension run. What the page asks for is
 * done here, with VS Code's own ways.
 */
import {existsSync} from "node:fs";
import * as vscode from "vscode";
import {pageHTML, pageOptions} from "./page.js";
import {keeps, Server} from "./server.js";

/**
 * @typedef {import("./messages.d.ts").FromPage} FromPage
 * @typedef {import("./messages.d.ts").ToPage} ToPage
 * @typedef {import("./messages.d.ts").Status} Status
 * @typedef {vscode.WebviewView | vscode.WebviewPanel} Holder
 *     the panel's view, or an editor tab
 */

/** @param {vscode.Uri} extension */
export function program(extension) {
    const set = vscode.workspace.getConfiguration("raggedyConsole").get("server", "");
    return set || vscode.Uri.joinPath(extension, "bin", "console").fsPath;
}

export class Console {
    /**
     * @param {Holder} holder
     * @param {{extension: vscode.Uri, log: vscode.LogOutputChannel}} context
     * @param {{session?: string, dir?: string}} start what a page with
     *     nothing saved shows: a session, or a new shell in dir
     * @param {(event: "change" | "focus" | "used" | "close" | "dispose") => void} on
     *     its status changed; it has the focus, or lost it; the user
     *     typed or clicked in it; its shell exited, so its
     *     place closes; its place was closed
     */
    constructor(holder, {extension, log}, start, on) {
        this.holder = holder;
        this.extension = extension;
        this.log = log;
        this.start = start;
        this.on = on;
        /** @type {Server | null} */
        this.server = null;
        /** The session it shows, once there's one. */
        this.session = "";
        this.dir = start.dir ?? "";
        /** Whether the session stays running as VS Code closes. */
        this.kept = false;
        this.focused = false;
        /** Whether to start a new shell, whatever session the page had. */
        this.fresh = false;
        /** @type {Status | null} */
        this.status = null;
        /** A note, like "Copied", while it's shown. */
        this.note = "";
        this.noteTimer = /** @type {NodeJS.Timeout | undefined} */ (undefined);
        holder.webview.options = pageOptions(extension);
        holder.webview.onDidReceiveMessage((/** @type {FromPage} */ m) => this.receive(m));
        holder.onDidDispose(() => {
            this.leave();
            on("dispose");
        });
        this.load();
    }

    /** Loads the page, which connects. */
    load() {
        this.holder.webview.html = pageHTML(this.holder.webview, this.extension, !("reveal" in this.holder));
    }

    /** Starts over with a new shell, in the folder the last was in. */
    restart() {
        this.start = {dir: this.dir};
        this.fresh = true;
        this.load();
    }

    /** @param {ToPage} m */
    post(m) {
        this.holder.webview.postMessage(m);
    }

    /** Leaves its session, which ends soon, unless it's attached to again. */
    leave() {
        this.server?.leave();
        this.server = null;
    }

    /**
     * Runs a server, for a page that has loaded, or lost its last one.
     * @param {{session?: string, dir?: string}} what
     */
    connect({session, dir}) {
        this.leave();
        const settings = vscode.workspace.getConfiguration("raggedyConsole");
        const shell = settings.get("shell", "");
        const keep = keeps(settings.get("keepSessions", ""), vscode.env.remoteName);
        // The start is for the first page only: loaded again, it says.
        const {start, fresh} = this;
        this.start = {};
        this.fresh = false;
        const what = {session: fresh ? "" : session || start.session, dir: dir || start.dir || defaultFolder(), shell, keep};
        const path = program(this.extension);
        if (process.platform === "win32" || !existsSync(path)) {
            this.post({type: "update", update: {type: "error", message: missing(path)}});
            this.post({type: "closed"});
            return;
        }
        const server = new Server(path, what, {
            kept: (yes) => {
                if (this.server !== server) return;
                this.kept = yes;
                this.on("change");
            },
            update: (update) => {
                if (this.server !== server) return;
                if (update.type === "hello") {
                    this.session = update.session ?? "";
                    this.dir = update.dir;
                } else if (update.type === "exit" || update.type === "dir") {
                    this.dir = update.dir;
                } else if (update.type === "closed" || update.type === "gone") {
                    this.session = "";
                }
                this.post({type: "update", update});
            },
            end: () => {
                if (this.server !== server) return;
                this.server = null;
                this.post({type: "closed"});
            },
            log: (line) => this.log.info(line),
        });
        this.server = server;
        this.kept = true; // unless it says
        this.post({type: "open"});
    }

    /** @param {FromPage} m */
    receive(m) {
        switch (m.type) {
            case "connect":
                return this.connect(m);
            case "request":
                return this.server?.send(m.request);
            case "close":
                return this.on("close");
            case "title":
                if ("reveal" in this.holder) this.holder.title = m.title;
                return;
            case "status":
                this.status = m.status;
                return this.on("change");
            case "note":
                this.note = m.text;
                clearTimeout(this.noteTimer);
                this.noteTimer = setTimeout(() => {
                    this.note = "";
                    this.on("change");
                }, 2000);
                return this.on("change");
            case "openURL":
                return void vscode.env.openExternal(vscode.Uri.parse(m.url));
            case "openFile":
                return void openFile(m.uri);
            case "focus":
                this.focused = m.on;
                return this.on("focus");
            case "used":
                return this.on("used");
        }
    }
}

/** Where a shell starts: the folder of the file being edited's, if there are several. */
function defaultFolder() {
    const at = vscode.window.activeTextEditor?.document.uri;
    const folder = at && vscode.workspace.getWorkspaceFolder(at) || vscode.workspace.workspaceFolders?.[0];
    return folder?.uri.fsPath;
}

/** @param {string} path the console's program, which isn't there */
function missing(path) {
    if (process.platform === "win32") {
        return "Shells run on Linux and macOS. To use the console on Windows, open the folder in WSL (the command \"WSL: Reopen Folder in WSL\") or over SSH, and install the extension there.";
    }
    return `There's no console at ${path}. To build it: npm run server, in the extension's folder.`;
}

/**
 * Opens what a file:// link names, as VS Code's terminal does: a file, at
 * the line and column its fragment has ("#12:5"); a folder, in the
 * Explorer, or if it isn't in the workspace, in a window.
 * @param {string} link
 */
async function openFile(link) {
    const {pathname, hash} = new URL(link);
    const uri = vscode.Uri.file(decodeURIComponent(pathname));
    try {
        const {type} = await vscode.workspace.fs.stat(uri);
        if (type & vscode.FileType.Directory) {
            const inside = vscode.workspace.getWorkspaceFolder(uri);
            await (inside ? vscode.commands.executeCommand("revealInExplorer", uri)
                : vscode.commands.executeCommand("vscode.openFolder", uri, {forceNewWindow: true}));
            return;
        }
        const [line, col] = hash.slice(1).split(":").map(Number);
        const at = line ? new vscode.Position(line - 1, col ? col - 1 : 0) : undefined;
        // By this, not showTextDocument, an image opens too.
        await vscode.commands.executeCommand("vscode.open", uri, at && {selection: new vscode.Range(at, at)});
    } catch {
        vscode.window.showErrorMessage(`Couldn't open ${uri.fsPath}`);
    }
}
