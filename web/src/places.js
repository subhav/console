/**
 * Where else the user can go from a console: the other sessions running on
 * its host, and other hosts. They're listed by the app, as the palette or the address's list opens.
 *
 * @typedef {import("./picker.js").Choice} Choice
 */
import {beside, listHosts, listSessions} from "./app.js";

const CONNECT = "Connect to";

export class Places {
    /**
     * @param {import("./session.js").Session<any>} session the console's
     * @param {() => import("./app.js").Place} place where it is
     * @param {object} on
     * @param {(place: import("./app.js").Place) => void} on.open opens a console there
     * @param {(place: import("./app.js").Place) => void} on.attach goes to a session: here, or in another console
     * @param {() => Choice[]} on.first what's offered first
     * @param {(id: string) => boolean} [on.shows] whether this window shows a session
     * @param {() => void} on.change called as what's known changes
     */
    constructor(session, place, on) {
        this.place = place;
        this.session = session;
        this.on = on;
        /** @type {import("./app.js").Listed[] | null} the host's other sessions; null until it has said */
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

    /** Finds out what there is to list. */
    list() {
        this.listSessions();
        this.listHosts();
    }

    async listSessions() {
        try {
            this.sessions = (await listSessions(this.place().host)).filter((s) => s.id !== this.session.id && !s.closing);
            this.problem = "";
        } catch (e) {
            this.problem = e instanceof Error ? e.message : String(e);
        }
        this.on.change();
    }

    async listHosts() {
        try {
            this.hosts = await listHosts(this.place().host);
        } catch {
            return; // the rest of the list is as good without
        }
        this.on.change();
    }

    /**
     * What the palette offers.
     * @param {string} typed
     * @returns {Choice[]}
     */
    choices(typed) {
        const list = [...this.on.first(), ...this.elsewhere()];
        if (/^[^\s-]\S*$/.test(typed) && !this.hosts.some((h) => h.name === typed)) {
            list.push({group: CONNECT, text: typed, run: () => this.on.open({host: typed, to: typed})});
        }
        return list;
    }

    /**
     * The sessions on its host, and the other hosts.
     * @returns {Choice[]}
     */
    elsewhere() {
        const {session, on} = this;
        const group = `Sessions on ${session.host || "this computer"}`;
        /** @type {Choice[]} */
        const list = [];
        for (const s of this.sessions ?? []) {
            const detail = [s.command || s.shell, ...(on.shows?.(s.id) ? ["open in this window"] : s.attached ? ["open in another window"] : [])].join(" · ");
            list.push({group, text: session.short(s.dir ?? ""), detail, run: () => on.attach(beside(this.place(), {session: s.id}))});
        }
        if (this.problem) list.push({group, text: this.problem.split("\n")[0]});
        else if (!this.sessions) list.push({group, text: "Looking for sessions..."});
        for (const h of this.hosts) {
            if (h.name === session.host) continue;
            list.push({group: CONNECT, text: h.name || "This computer", run: () => on.open({host: h.host, to: h.name})});
        }
        return list;
    }
}
