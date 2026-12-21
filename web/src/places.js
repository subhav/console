/**
 * Where else the user can go: the sessions running on this window's host,
 * and other hosts. They're listed by the app, as the picker opens.
 *
 * @typedef {{id: string, shell: string, dir?: string, command?: string, attached: boolean, closing?: boolean}} Listed
 *     a session, as console sessions -json lists it
 * @typedef {import("./picker.js").Choice} Choice
 */
import {serverURL} from "./connection.js";
import {MAC} from "./keys.js";

export class Places {
    /**
     * @param {import("./session.js").Session<any>} session this window's
     * @param {object} on
     * @param {(place: import("./connection.js").Place) => void} on.open opens a window
     * @param {(id: string) => void} on.attach goes to a session: here, or in a window
     * @param {() => void} on.detach closes the window, leaving its session running
     * @param {() => void} on.change called as what's known changes
     */
    constructor(session, on) {
        this.session = session;
        this.on = on;
        /** @type {Listed[] | null} the host's other sessions; null until it has said */
        this.sessions = null;
        /** Why they couldn't be listed, if they couldn't. */
        this.problem = "";
        /** @type {{host: string, name: string}[]} */
        this.hosts = [];
    }

    /** How many sessions have no window. */
    get detached() {
        return this.sessions?.filter((s) => !s.attached).length ?? 0;
    }

    /** Asks for the sessions, over ssh if need be. */
    async listSessions() {
        try {
            /** @type {Listed[]} */
            const all = await get("/sessions");
            this.sessions = all.filter((s) => s.id !== this.session.id && !s.closing);
            this.problem = "";
        } catch (e) {
            this.problem = e instanceof Error ? e.message : String(e);
        }
        this.on.change();
    }

    async listHosts() {
        try {
            this.hosts = await get("/hosts");
        } catch {
            return; // the rest of the list is as good without
        }
        this.on.change();
    }

    /**
     * What the picker offers.
     * @param {string} typed
     * @returns {Choice[]}
     */
    choices(typed) {
        const {session, on} = this;
        const here = session.host || "this computer";
        const group = `Sessions on ${here}`;
        /** @type {Choice[]} */
        const list = [{text: "New window", detail: MAC ? "Cmd-N" : "Ctrl-N", run: () => on.open({dir: session.dir})}];
        if (session.connected) list.push({text: "Detach", detail: "Close the window, and leave its session running", run: on.detach});
        for (const s of this.sessions ?? []) {
            const detail = [s.command || s.shell, ...(s.attached ? ["open in another window"] : [])].join(" · ");
            list.push({group, text: session.short(s.dir ?? ""), detail, run: () => on.attach(s.id)});
        }
        if (this.problem) list.push({group, text: this.problem.split("\n")[0]});
        else if (!this.sessions) list.push({group, text: "Looking for sessions..."});
        const connect = "Connect to";
        for (const h of this.hosts) {
            if (h.name === session.host) continue;
            list.push({group: connect, text: h.name || "This computer", run: () => on.open({host: h.host, to: h.name})});
        }
        if (/^[^\s-]\S*$/.test(typed) && !this.hosts.some((h) => h.name === typed)) {
            list.push({group: connect, text: typed, run: () => on.open({host: typed, to: typed})});
        }
        return list;
    }
}

/**
 * Gets JSON from the app.
 * @param {string} path
 */
async function get(path) {
    const r = await fetch(serverURL(path));
    if (!r.ok) throw new Error((await r.text()).trim());
    return r.json();
}
