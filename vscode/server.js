/**
 * Runs the console's server (console server), which runs shells, and speaks
 * the session protocol (web/src/console/protocol.d.ts) on its stdin and stdout, a
 * JSON message a line.
 */
import {execFile, spawn} from "node:child_process";
import {createInterface} from "node:readline";

/** The session protocol's version, which the page speaks (session/protocol). */
export const VERSION = 3;

/**
 * @typedef {import("../web/src/console/protocol.d.ts").Request} Request
 * @typedef {import("../web/src/console/protocol.d.ts").Update} Update
 */

/**
 * The environment for shells: this process's, without what VS Code put in
 * it for itself, which would have, say, an Electron app run as Node. As in
 * VS Code's terminal, the code command is left what it needs to open files
 * in this window.
 * @param {NodeJS.ProcessEnv} env
 */
export function shellEnv(env) {
    const keep = ["VSCODE_IPC_HOOK_CLI"];
    const own = /^(VSCODE_|ELECTRON_|APPLICATION_INSIGHTS_)|^(CHROME_DESKTOP|GDK_PIXBUF_MODULE_FILE|GDK_PIXBUF_MODULEDIR)$/;
    return Object.fromEntries(Object.entries(env).filter(([name]) => keep.includes(name) || !own.test(name)));
}

/**
 * Whether new sessions are to be kept.
 * @param {string} setting raggedyConsole.keepSessions
 * @param {string | undefined} remote what VS Code calls the kind of remote
 *     it's connected to ("ssh-remote", "tunnel"), if it is. WSL is one to it,
 *     but is on the user's own computer.
 */
export function keeps(setting, remote) {
    return setting === "always" || setting === "remote" && !!remote && remote !== "wsl";
}

/** A server: a connection to one session. */
export class Server {
    /**
     * @param {string} program the console
     * @param {{session?: string, dir?: string, shell?: string, keep?: boolean}} what
     *     the session to attach to; or for a new one, where, which shell, and
     *     whether to keep it
     * @param {object} on
     * @param {(u: Update) => void} on.update
     * @param {(yes: boolean) => void} on.kept whether the session stays
     *     running without a client, and others may attach to it: said as it
     *     changes, and first if it doesn't
     * @param {() => void} on.end it ended, for whatever reason
     * @param {(line: string) => void} on.log
     */
    constructor(program, {session, dir, shell, keep}, on) {
        const args = ["server"];
        if (!keep) args.push("-private");
        if (session) args.push(`-attach=${session}`);
        if (dir) args.push(`-dir=${dir}`);
        if (shell) args.push(`-shell=${shell}`);
        this.child = spawn(program, args, {env: shellEnv(process.env), stdio: "pipe"});
        this.child.stdin.on("error", () => {}); // it ended first
        this.child.on("error", (e) => {
            on.update({type: "error", message: `Couldn't run ${program}: ${e.message}`});
            on.end();
        });
        createInterface({input: this.child.stderr}).on("line", on.log);
        const lines = createInterface({input: this.child.stdout});
        lines.on("line", (line) => {
            if (!line.startsWith("{")) return on.log(line);
            const m = JSON.parse(line);
            if (m.type === "private" || m.type === "keep") return on.kept(m.type === "keep");
            /** @type {Update} */
            const u = m;
            if (u.type === "hello" && u.version !== VERSION) {
                on.update({type: "error", message: `${program} speaks version ${u.version} of the console's protocol, and this extension ${VERSION}: update the older.`});
                return this.child.kill();
            }
            on.update(u);
        });
        // After all it said.
        lines.on("close", () => on.end());
    }

    /** @param {Request} r */
    send(r) {
        this.child.stdin.write(`${JSON.stringify(r)}\n`);
    }

    /**
     * Has the session stay running without a client, for others to attach to
     * too; or not. It answers (see on.kept).
     * @param {boolean} yes
     */
    keep(yes) {
        this.child.stdin.write(`{"type":"${yes ? "keep" : "private"}"}\n`);
    }

    /**
     * Leaves the session, on purpose: it waits a minute for another to
     * attach, as this page does if it's only loading again, and ends.
     */
    leave() {
        this.child.stdin.end(`{"type":"bye"}\n`);
    }
}

/**
 * The sessions running, as console sessions lists them.
 * @param {string} program the console
 * @returns {Promise<{id: string, shell: string, dir?: string, command?: string, attached: boolean, private?: boolean, closing?: boolean, agent?: string}[]>}
 */
export function sessions(program) {
    return new Promise((resolve, reject) => {
        execFile(program, ["sessions", "-json"], (e, out) => (e ? reject(e) : resolve(JSON.parse(out))));
    });
}
