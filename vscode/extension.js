/**
 * Raggedy Console for VS Code: a console in the panel, and others in editor
 * tabs. The page is the console's own web client, without its app: the
 * extension runs the server (console server), and passes messages between
 * them.
 *
 * @license GPL-3.0
 */
import {dirname} from "node:path";
import * as vscode from "vscode";
import {Console, program} from "./console.js";
import {sessions} from "./server.js";

const VIEW = "raggedyConsole.panel";
const EDITOR = "raggedyConsole.editor";

/** @type {Set<Console>} */
const consoles = new Set();

/** Sets what package.json's "when" clauses ask. @param {string} key @param {boolean} on */
const setContext = (key, on) => vscode.commands.executeCommand("setContext", key, on);

/** @param {vscode.ExtensionContext} ctx */
export function activate(ctx) {
    const log = vscode.window.createOutputChannel("Raggedy Console", {log: true});
    const context = {extension: ctx.extensionUri, log};
    /** The last console used, or shown, which commands are for. @type {Console | null} */
    let current = null;
    /** @type {Console | null} the panel's */
    let panel = null;

    const status = vscode.window.createStatusBarItem("raggedyConsole.status", vscode.StatusBarAlignment.Left);
    status.name = "Console";
    status.command = "raggedyConsole.sessions";

    /** Shows the current console's status, while it can be seen. */
    const showStatus = () => {
        setContext("raggedyConsole.kept", !!current?.kept);
        setContext("raggedyConsole.panelKept", !!panel?.kept);
        const s = current?.holder.visible && current.status;
        if (!current || !s) return status.hide();
        status.text = statusText(s, current.note);
        status.tooltip = s.problem || [`${s.where} (${s.shell})`, ...s.shown.map((x) => `${x.name}: ${x.text}`)].join("\n");
        status.show();
    };

    /** For keybindings: VS Code knows which editor tab has the focus, but not a view in the panel. */
    const showFocus = () => {
        const focused = [...consoles].filter((c) => c.focused);
        setContext("raggedyConsole.focus", focused.length > 0);
        setContext("raggedyConsole.panelFocus", focused.some((c) => !("reveal" in c.holder)));
    };

    /**
     * @param {import("./console.js").Holder} holder
     * @param {{session?: string, dir?: string}} start
     * @param {() => void} close what to do as its shell exits
     */
    const add = (holder, start, close) => {
        const c = new Console(holder, context, start, (event) => {
            if (event === "focus") showFocus();
            else if (event === "used") current = c;
            else if (event === "close") close();
            else if (event === "dispose") {
                consoles.delete(c);
                if (current === c) current = null;
                setContext("raggedyConsole.open", consoles.size > 0);
                showFocus();
            }
            showStatus();
        });
        consoles.add(c);
        current ??= c;
        setContext("raggedyConsole.open", true);
        return c;
    };

    /**
     * Opens a console in an editor tab.
     * @param {{session?: string, dir?: string}} start
     * @param {vscode.ViewColumn} [column]
     */
    const open = (start, column = vscode.ViewColumn.Active) => {
        addEditor(vscode.window.createWebviewPanel(EDITOR, "Console", column, {retainContextWhenHidden: true}), start);
    };
    /** @param {vscode.WebviewPanel} tab @param {{session?: string, dir?: string}} start */
    const addEditor = (tab, start) => {
        tab.iconPath = new vscode.ThemeIcon("terminal");
        const c = add(tab, start, () => tab.dispose());
        const shown = () => {
            if (tab.active) current = c;
            showStatus();
        };
        tab.onDidChangeViewState(shown);
        shown();
    };

    /** Where a new console starts: where the current one is. */
    const here = () => ({dir: current?.dir});

    /** @param {string} name @param {(...args: any[]) => any} f */
    const command = (name, f) => vscode.commands.registerCommand(`raggedyConsole.${name}`, f);
    ctx.subscriptions.push(
        log,
        status,
        vscode.window.registerWebviewViewProvider(VIEW, {
            resolveWebviewView(view) {
                // As its shell exits, the panel closes, as the terminal's
                // does; shown again, there's a new shell.
                let ended = false;
                const c = add(view, {}, () => {
                    ended = true;
                    vscode.commands.executeCommand("workbench.action.closePanel").then(() => {
                        // It isn't in the panel: the user moved it.
                        if (view.visible) renew();
                    });
                });
                const renew = () => {
                    if (!ended) return;
                    ended = false;
                    c.restart();
                };
                current = panel = c;
                view.onDidDispose(() => (panel = null));
                view.onDidChangeVisibility(() => {
                    if (view.visible) {
                        current = c;
                        renew();
                    } else {
                        c.focused = false; // its page may not say
                        showFocus();
                    }
                    showStatus();
                });
            },
        }, {webviewOptions: {retainContextWhenHidden: true}}),
        // Editor tabs come back as the window reloads, each to its session.
        vscode.window.registerWebviewPanelSerializer(EDITOR, {
            async deserializeWebviewPanel(tab) {
                addEditor(tab, {});
            },
        }),
        command("new", () => open(here())),
        command("newToSide", () => open(here(), vscode.ViewColumn.Beside)),
        command("openHere", async (/** @type {vscode.Uri} */ uri) => {
            const {type} = await vscode.workspace.fs.stat(uri);
            open({dir: type & vscode.FileType.Directory ? uri.fsPath : dirname(uri.fsPath)});
        }),
        command("find", () => {
            if (!current) return;
            if ("reveal" in current.holder) current.holder.reveal();
            else current.holder.show();
            current.post({type: "find"});
        }),
        // For the current console, and in the panel's menu, for its.
        ...Object.entries({
            restart: (/** @type {Console} */ c) => c.restart(),
            detach: (/** @type {Console} */ c) => c.post({type: "detach"}),
            keep: (/** @type {Console} */ c) => c.server?.keep(true),
            dontKeep: (/** @type {Console} */ c) => c.server?.keep(false),
        }).flatMap(([name, run]) => [
            command(name, () => current && run(current)),
            command(`panel.${name}`, () => panel && run(panel)),
        ]),
        command("showLog", () => log.show()),
        command("sessions", async () => {
            const pick = await vscode.window.showQuickPick(otherSessions(program(ctx.extensionUri)), {
                placeHolder: "A session to attach to",
            });
            if (pick?.id) open({session: pick.id});
        }),
    );
}

/**
 * The sessions that no console here shows, to pick from.
 * @param {string} path the console's program
 * @returns {Promise<(vscode.QuickPickItem & {id?: string})[]>}
 */
async function otherSessions(path) {
    const shown = new Set([...consoles].map((c) => c.session));
    const others = (await sessions(path)).filter((s) => !shown.has(s.id) && !s.private && !s.closing);
    if (!others.length) return [{label: "No other sessions"}];
    return others.map((s) => ({
        label: s.dir || s.shell,
        description: s.command || s.shell,
        detail: s.attached ? "Open in another window" : undefined,
        id: s.id,
    }));
}

/** VS Code's icons for the shell's state. It has none for nix. @type {{[kind: string]: string}} */
const icons = {vcs: "$(git-branch)", python: "$(python)", container: "$(package)"};

/**
 * @param {import("./messages.d.ts").Status} s
 * @param {string} note
 */
function statusText(s, note) {
    // "$(" would start an icon.
    const plain = (/** @type {string} */ t) => t.replaceAll("$(", "$\u200b(");
    if (note) return `$(terminal) ${plain(note)}`;
    if (s.problem) return `$(warning) ${plain(s.problem.split("\n")[0])}`;
    const shown = s.shown.map(({icon, text}) => `${icon && icons[icon] || ""} ${plain(text)}`.trim());
    return ["$(terminal)", plain(s.where), ...shown, ...s.modes].join("  ");
}
