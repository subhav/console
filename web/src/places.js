/**
 * Where else the user can go from a window's consoles, which are all on one
 * host: the other sessions running there, and other hosts. They're listed by
 * the app, as the list that has them opens: the address's, or the palette.
 *
 * @typedef {import("./picker.js").Choice} Choice
 * @typedef {import("./app.js").Place} Place
 */
import {beside, listHosts, listSessions, localPlace, sameHost, shownSessions} from "./app.js";

const CONNECT = "Connect to";

export class Places {
    /**
     * @param {() => import("./tab.js").Tab} front the console in front
     * @param {object} on
     * @param {(place: Place) => void} on.open opens a console on a host: a window, or in a browser, a tab
     * @param {string} on.opens where that is, on another host, if it's worth saying: "new window"
     * @param {(place: Place) => void} on.attach goes to a session: here, or in another console
     * @param {(id: string) => boolean} on.shows whether this window shows a session
     * @param {() => void} on.change called as what's known changes
     */
    constructor(front, on) {
        this.front = front;
        this.on = on;
        /** @type {import("./app.js").Listed[] | null} the host's sessions; null until it has said */
        this.sessions = null;
        /** @type {string[]} the shells the host has, besides the usual */
        this.shells = [];
        /** @type {string[]} those the app's windows show */
        this.shown = [];
        /** Why they couldn't be listed, if they couldn't. */
        this.problem = "";
        /** @type {{host: string, name: string}[]} */
        this.hosts = [];
    }

    get session() {
        return this.front().session;
    }

    /** The host's other sessions than the one in front. */
    get others() {
        return this.sessions?.filter((s) => s.id !== this.session.id && !s.closing);
    }

    /** What the host is called: as the user goes to it, or its own name. */
    get host() {
        return this.front().place.to || this.session.host;
    }

    /** Whether it's another machine than the user's. */
    get remote() {
        return Boolean(this.session.host) || !sameHost(this.front().place, localPlace());
    }

    /** How many sessions have no window. */
    get detached() {
        return this.others?.filter((s) => !s.attached && !this.on.shows(s.id)).length ?? 0;
    }

    /** Finds out what there is to list. */
    list() {
        this.listSessions();
        this.listHosts();
    }

    async listSessions() {
        try {
            const [{sessions, shells = []}, shown] = await Promise.all([listSessions(this.front().place.host), shownSessions()]);
            Object.assign(this, {sessions, shells, shown});
            this.problem = "";
        } catch (e) {
            this.problem = e instanceof Error ? e.message : String(e);
        }
        this.on.change();
    }

    async listHosts() {
        try {
            this.hosts = await listHosts(this.front().place.host);
        } catch {
            return; // the rest of the list is as good without
        }
        this.on.change();
    }

    /**
     * The other sessions on its host, or why there are none to show.
     * @returns {Choice[]}
     */
    sessionChoices() {
        const {session, others, on} = this;
        const group = `Sessions on ${this.host || "this computer"}`;
        if (this.problem) return [{group, text: this.problem.split("\n")[0]}];
        if (!others) return [{group, text: "Looking for sessions…"}];
        return others.map((s) => {
            const [state, action] = on.shows(s.id) ? ["in this window", "Switch to"]
                : this.shown.includes(s.id) ? ["in another window", "Switch to"]
                : s.attached ? ["open elsewhere", "Take over"]
                : [`${s.lost ? "connection lost" : "detached"} ${ago(Date.now() - (s.since ?? Date.now()))}`, "Attach"];
            return {
                group, id: s.id, text: session.short(s.dir ?? ""), detail: `${s.command || s.shell} · ${state}`, action,
                run: () => on.attach(beside(this.front().place, {session: s.id})),
            };
        });
    }

    /**
     * The other hosts; and one typed, if that could be one: even its own,
     * for another window there.
     * @param {string} [typed]
     * @returns {Choice[]}
     */
    hostChoices(typed = "") {
        const names = this.hosts.map((h) => h.name).filter((name) => name !== (this.front().place.to ?? ""));
        if (/^[^\s/:~.-][^\s/:]*$/.test(typed) && !names.includes(typed)) names.push(typed);
        return names.map((name) => this.connect(name));
    }

    /**
     * To go to a host, and a folder there.
     * @param {string} name
     * @param {string} [dir]
     * @returns {Choice}
     */
    connect(name, dir) {
        const {host} = this.hosts.find((h) => h.name === name) ?? {host: name};
        const place = {host, to: name, ...(dir && dir !== "~" ? {dir} : {})};
        return {group: CONNECT, text: dir ? `${name}:${dir}` : name || "This computer", detail: this.on.opens, run: () => this.on.open(place)};
    }
}

/** How long, roughly: "2 hours ago". @param {number} ms */
function ago(ms) {
    const minutes = ms / 60_000;
    const [n, unit] = minutes < 1 ? [0, ""] : minutes < 60 ? [minutes, "minute"] : minutes < 48 * 60 ? [minutes / 60, "hour"] : [minutes / 60 / 24, "day"];
    return unit ? new Intl.RelativeTimeFormat("en").format(-Math.floor(n), /** @type {Intl.RelativeTimeFormatUnit} */ (unit)) : "just now";
}
