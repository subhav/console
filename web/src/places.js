/**
 * Where else the user can go from a window's consoles, which are all on one
 * host: the other sessions running there, its ports that are forwarded, folders
 * the user has run commands in, shortcuts, and other hosts. The app is asked for them as a list that has them opens; and for
 * what the buttons say, as that may have changed (refresh).
 *
 * @typedef {import("./ui/choices.js").Choice & {folder?: string}} Choice with the folder it goes to, if that's on this host
 * @typedef {import("./app-protocol").Place} Place
 * @typedef {import("./app-protocol").KeptConversation} KeptConversation
 */
import {beside, findConversations, forgetFolder, isRemote, keepConversations, listConversations, listFolders, listHosts, listPorts, listSessions, localPlace, removeConversation, sameHost, shownSessions, stopForwarding, useFolder, watchSessions} from "./app.js";
import {hasWords} from "./ui/choices.js";
import {menuKey} from "./ui/keys.js";
import {tip} from "./ui/platform.js";
import {baseName} from "./session.js";
import {settings, trying} from "./settings-file.js";
import {onlyGoes} from "./shortcuts.js";
import {ago} from "./time.js";

export class Places {
    /**
     * @param {() => import("./tab.js").Tab} front the console in front
     * @param {object} on
     * @param {(place: Place) => void} on.open opens a console on a host: a window, or in a browser, a tab
     * @param {string} on.opens where that is, on another host, if it's worth saying: "new window"
     * @param {(place: Place) => void} on.tab opens a console on this host, in a tab
     * @param {(place: Place) => void} on.attach goes to a session: where it's shown, or in another tab
     * @param {(id: string) => boolean} on.shows whether this window shows a session
     * @param {(id: string) => boolean} on.leaves whether it's just being put aside, which the host has yet to say
     * @param {() => void} on.change called as what's known changes
     */
    constructor(front, on) {
        this.front = front;
        this.on = on;
        /** @type {import("./app-protocol").Listed[] | null} the host's sessions; null until it has said */
        this.sessions = null;
        /** @type {string[]} the shells the host has, besides the usual */
        this.shells = [];
        /** The usual one. */
        this.shell = "";
        /** @type {string[]} those the app's windows show */
        this.shown = [];
        /** Why they couldn't be listed, if they couldn't. */
        this.problem = "";
        /** @type {import("./app-protocol").KnownHost[]} */
        this.hosts = [];
        /** @type {import("./app-protocol").UsedFolder[]} on any host, the last first */
        this.folders = [];
        /** @type {import("./app-protocol").KeptConversation[]} on any host */
        this.conversations = [];
        /** The last folder this window said a command was run in. */
        this.used = "";
        /** @type {import("./app-protocol").Port[]} the host's that are this computer's too */
        this.ports = [];
        /** @type {Map<number, string>} the address last opened on each, there: which may have a path, or a key in it */
        this.pages = new Map();
        /** @type {ReturnType<typeof watchSessions> | undefined} says as the sessions change, while it lasts */
        this.watch = undefined;
    }

    /** The host's other sessions than the one in front, unless that's just being put aside. */
    get others() {
        return this.sessions?.filter((s) => (s.id !== this.front().id || this.on.leaves(s.id)) && !s.closing);
    }

    /** What the host is called: as the user goes to it, or its own name. */
    get host() {
        return this.front().place.to || this.front().host;
    }

    /** What the app calls it; "" if it has no name. */
    get at() {
        return this.front().place.to ?? "";
    }

    /** Without its domain, "devbox" of "devbox.example.com", unless it's an address. */
    get shortHost() {
        return this.host.replace(/([^.@]+)\.[^@]*[^.\d@][^@]*$/, "$1");
    }

    /** What the list of its other sessions is headed. */
    get sessionsTitle() {
        return `Other sessions${this.shortHost && ` on ${this.shortHost}`}`;
    }

    /** Whether it's one that the app goes to over ssh. */
    get remote() {
        return isRemote(this.front().place);
    }

    /** Whether it's to be said which it is: it's not where the user is by default, or the shell says it's on another. */
    get elsewhere() {
        return Boolean(this.front().host) || !sameHost(this.front().place, localPlace());
    }

    /** Where windows open. @returns {Place} */
    usual() {
        return settings.host ? {host: this.known(settings.host).host, to: settings.host} : localPlace();
    }

    /** The sessions that have no window. */
    get detached() {
        return this.others?.filter((s) => !s.attached && !this.on.shows(s.id)) ?? [];
    }

    /** Those that have no window, and need the user, or have ended what they were doing since one left them. */
    get needing() {
        return this.detached.filter((s) => !["", "busy"].includes(stateOf(s)));
    }

    /** Asks again for what the bar shows: the sessions, the ports, and the folders its list has. */
    refresh() {
        if (!this.watch || this.watch.readyState > WebSocket.OPEN) {
            this.watch = watchSessions(this.front().place.host, (sessions) => {
                this.sessions = sessions;
                this.on.change();
                shownSessions().then((shown) => {
                    this.shown = shown;
                    this.on.change();
                }, () => {}); // it's going
            });
        }
        this.listSessions();
        this.listPorts();
        this.listFolders();
        this.listConversations();
    }

    async listSessions() {
        try {
            const [{sessions, shells, shell}, shown] = await Promise.all([listSessions(this.front().place.host), shownSessions()]);
            Object.assign(this, {sessions, shell, shells: shells.filter((s) => s !== shell), shown});
            this.problem = "";
        } catch (e) {
            this.problem = e instanceof Error ? e.message : String(e);
        }
        this.on.change();
    }

    async listHosts() {
        try {
            this.hosts = await listHosts();
        } catch {
            return; // the rest of the list is as good without
        }
        this.on.change();
    }

    async listFolders() {
        try {
            this.folders = await listFolders();
        } catch {
            return;
        }
        this.on.change();
    }

    /** Has a folder be the last used on the host, as a command was run in it. @param {string} dir with home as ~ */
    useFolder(dir) {
        if (dir === this.used) return;
        this.used = dir;
        useFolder({host: this.at, dir}).then(() => this.listFolders(), console.warn);
    }

    /** Offers a folder no more, till it's used again. @param {string} dir @param {string} [host] if not this one */
    forgetFolder(dir, host = this.at) {
        this.used = "";
        forgetFolder({host, dir}).then(() => this.listFolders(), console.warn);
    }

    async listConversations() {
        if (!trying("agents")) return;
        try {
            this.conversations = await listConversations();
        } catch {
            return;
        }
        this.on.change();
    }

    /**
     * Keeps what a tab's agent has listed, to be found without one.
     * @param {import("./tab.js").Tab} tab
     * @param {import("./agent.js").Past[]} listed
     * @param {string} [dir] whose they are, if not all
     */
    async keepListed(tab, listed, dir) {
        const conversations = listed.map((past) => ({dir: tab.short(past.cwd), id: past.sessionId, title: past.title ?? "", updated: past.updatedAt ?? ""}));
        await keepConversations({host: tab.place.to ?? "", ...dir ? {dir: tab.short(dir)} : {}, conversations}).catch(console.warn);
        await this.listConversations();
    }

    /** Has the app know of the conversations there are, if the host can say with no agent. @param {string} [dir] those in a folder; or all, or the latest of many */
    async refreshConversations(dir = "") {
        if (!trying("agents")) return;
        const tab = this.front(), {host, to = ""} = tab.place;
        await findConversations(host, dir).then((found) => keepConversations({host: to, dir, conversations: found.map((c) => ({dir: tab.short(c.dir), id: c.id, title: c.title, updated: c.updated}))}), () => {});
        await this.listConversations();
    }

    /** The conversations there are, the last first: but the one in the tab in front. @param {(c: KeptConversation) => boolean} which */
    conversationsThat(which) {
        const {place} = this.front();
        return this.conversations.filter((c) => c.id !== place.agent && which(c))
            .sort((a, b) => (Date.parse(b.updated) || 0) - (Date.parse(a.updated) || 0));
    }

    /**
     * Those whose titles have what's typed: in a folder, then in others on the
     * host, and if they're wanted, on any.
     * @param {string} typed
     * @param {string} dir
     * @param {boolean} [anywhere]
     * @returns {Choice[]}
     */
    conversationsNamed(typed, dir, anywhere) {
        const all = this.conversationsThat((c) => (anywhere || c.host === this.at) && hasWords(c.title, typed));
        const near = (/** @type {KeptConversation} */ c) => c.host !== this.at ? 2 : c.dir !== dir ? 1 : 0;
        return all.sort((a, b) => near(a) - near(b)).map((c) => this.conversationChoice(c, "Conversations", dir));
    }

    /**
     * @param {KeptConversation} c
     * @param {string} group
     * @param {string} dir the folder that needn't be said
     * @param {{text: string, typed: string}} [found] what's in it, of what was looked for
     * @returns {Choice}
     */
    conversationChoice(c, group, dir, found) {
        const {id, host, title} = c;
        const away = host !== this.at, {host: to} = this.known(host);
        const where = away ? `${host || "This computer"}:${c.dir}` : c.dir !== dir && c.dir;
        return {
            group, id, text: title || "Untitled", detail: [where, c.updated && ago(Date.parse(c.updated), "narrow")].filter(Boolean).join(" · "),
            ...found ? {under: found.text, marks: found.typed} : {},
            ...away ? {hue: this.colored(host), opens: this.on.opens, run: () => this.on.open({host: to, to: host, dir: c.dir, agent: id})}
                : {run: () => this.front().goToConversation({...c, find: found && sought(found)})},
            close: {
                name: tip("Remove", menuKey("Shift-Delete")),
                run: () => removeConversation({host, id}).then(() => this.listConversations(), console.warn),
            },
        };
    }

    async listPorts() {
        try {
            this.ports = await listPorts(this.front().place.host);
        } catch {
            return; // they're as they were, as far as it's known
        }
        this.on.change();
    }

    /**
     * The other sessions on its host, those left running first, each by its
     * command, or the folder it's idle in; or why there are none to show.
     * @returns {Choice[]}
     */
    sessionChoices() {
        const {others, on, host} = this;
        if (this.problem) return [{group: "Sessions", text: this.problem.split("\n")[0]}];
        if (!others) return [{group: "Sessions", text: "Looking for sessions…"}];
        /** @type {Record<string, Choice[]>} */
        const groups = {detached: [], window: [], elsewhere: [], here: []};
        for (const s of others) {
            const [where, group, action] = on.shows(s.id) ? ["here", "In this window", "Switch to"]
                : this.shown.includes(s.id) ? ["window", "In another window", "Switch to"]
                : s.attached ? ["elsewhere", "Open elsewhere", "Open"]
                : ["detached", `Detached${host && ` on ${host}`}`, "Attach"];
            const dir = this.front().short(s.dir ?? "");
            const since = where === "detached" ? ago(s.since) : "";
            groups[where].push({
                group, id: s.id, text: s.command || dir, detail: [s.command && dir, since].filter(Boolean).join(" · "), action,
                run: () => on.attach(this.sessionPlace(s)),
            });
        }
        return Object.values(groups).flat();
    }

    /**
     * Those that aren't in this window, as rows for the sessions button's
     * list: like a tab each, by its command, and under it, where; or if it's
     * idle, by its folder.
     * @returns {Choice[]}
     */
    sessionRows() {
        const {others, on, sessionsTitle: group} = this;
        const front = this.front();
        if (this.problem) return [{group, text: this.problem.split("\n")[0]}];
        if (!others) return [{group, text: "Looking for sessions…"}];
        const elsewhere = others.filter((s) => !on.shows(s.id)).sort((a, b) => (b.since ?? 0) - (a.since ?? 0));
        const idle = elsewhere.filter((s) => !s.command).map((s) => baseName(front.short(s.dir ?? "")));
        const row = (/** @type {import("./app-protocol").Listed} */ s) => ({group, ...this.sessionRow(s, idle)});
        const left = (/** @type {import("./app-protocol").Listed} */ s) => !s.attached || on.leaves(s.id);
        // Those left running first, from the last one left.
        return [...elsewhere.filter(left).map(row), ...elsewhere.filter((s) => !left(s)).map(row)];
    }

    /**
     * A session's row there; or for one that's shown here, that it would have.
     * @param {import("./app-protocol").Listed} s
     * @param {string[]} [idle] what the idle ones there are called: those that share a name have their whole path
     * @returns {Choice}
     */
    sessionRow(s, idle = []) {
        const {on} = this;
        const front = this.front();
        const open = s.attached && !on.shows(s.id) && !on.leaves(s.id);
        const dir = front.short(s.dir ?? "");
        const name = baseName(dir);
        const alone = idle.filter((n) => n === name).length < 2;
        const state = stateOf(s);
        const ran = s.command || state && s.last?.command;
        const says = {"": "", busy: s.activity?.text, asking: s.activity?.text || "Waiting for input", done: s.activity?.text || "Finished", failed: s.activity?.text || "Failed"}[state];
        return {
            id: s.id, icon: s.agent ? "agent" : "console", state,
            text: ran || (alone ? name : dir),
            under: [says, ran && dir, open && (this.shown.includes(s.id) ? "In another window" : "Open elsewhere")].filter(Boolean).join(" · "),
            detail: s.attached ? "" : ago(state ? s.activity?.since : s.since, "narrow"),
            run: () => on.attach(this.sessionPlace(s)),
        };
    }

    /** Where a session is, for a tab to show it. @param {{id: string, agent?: string}} s @returns {Place} */
    sessionPlace({id: session, agent}) {
        return beside(this.front().place, {session, ...agent ? {agent} : {}});
    }

    /**
     * The row a tab here would have there.
     * @param {import("./tab.js").Tab} tab
     * @returns {Choice}
     */
    rowOf(tab) {
        const s = this.sessions?.find((s) => s.id === tab.id);
        return s ? this.sessionRow(s) : {id: tab.id, icon: tab.icon === "agent" ? "agent" : "console", text: tab.folder};
    }

    /**
     * The other hosts; and one typed, if that could be one: even its own,
     * for another window there.
     * @param {string} [typed]
     * @returns {Choice[]}
     */
    hostChoices(typed = "") {
        const at = this.hosts.find((h) => h.host === this.front().place.host) ?? this.known(this.at);
        const others = this.hosts.filter((h) => h !== at || typed && h.name === typed);
        if (/^[^\s/:~.-][^\s/:]*$/.test(typed) && !others.some((h) => h.name === typed)) others.push(this.known(typed));
        return others.map((h) => this.connect(h));
    }

    /**
     * The host's ports that are forwarded, each to open its page again, or to
     * stop.
     * @returns {Choice[]}
     */
    portChoices() {
        const tab = this.front();
        const group = `Port forwarding from ${this.shortHost}`;
        return this.ports.map(({there, here}) => ({
            group,
            text: `localhost:${here}`, detail: here === there ? "" : `from port ${there}`, id: String(there),
            run: () => tab.openURL(this.pages.get(there) ?? `http://localhost:${there}/`),
            close: {
                name: tip(`Stop forwarding port ${there}`),
                run: () => stopForwarding(tab.place.host, there).then(() => this.listPorts(), console.warn),
            },
        }));
    }

    /**
     * The shortcuts, on this host or on any. What one does is by what's in it:
     * the shell goes to a folder here; for another shell, or a command, there's
     * a tab; and for another host, a window.
     * @param {boolean} [any]
     * @returns {Choice[]}
     */
    shortcutChoices(any = true) {
        return settings.shortcuts.filter((s) => any || this.here(s)).map((s) => {
            const here = this.here(s), stays = here && onlyGoes(s);
            const {host = "", folder, shell, run} = s;
            const address = here ? folder : `${host || "This computer"}:${folder}`;
            return {
                group: "Shortcuts", id: JSON.stringify(s), text: s.name, named: true, hue: this.colored(host), folder: here ? folder : undefined,
                detail: [address, shell && baseName(shell), run?.split("\n")[0]].filter(Boolean).join(" · "),
                opens: stays ? this.front().goesIn : here ? "new tab" : this.on.opens,
                run: () => stays ? this.front().goTo(folder) : here ? this.on.tab(this.shortcutPlace(s)) : this.on.open(this.shortcutPlace(s)),
            };
        });
    }

    /** Whether a shortcut is on this host. @param {import("./settings.js").Shortcut} s */
    here(s) {
        return (s.host ?? "") === this.at;
    }

    /** @param {import("./settings.js").Shortcut} s @returns {Place} */
    shortcutPlace(s) {
        const {host = "", folder: dir, shell, run} = s;
        return {...this.here(s) ? beside(this.front().place, {}) : {host: this.known(host).host, to: host}, dir, shell, run};
    }

    /**
     * The hosts with a name: a distribution of WSL's, then one by ssh, if there are both;
     * or one by ssh that the app doesn't know.
     * @param {string} name
     */
    named(name) {
        const known = this.hosts.filter((h) => h.name === name);
        return known.length ? known : [/** @type {import("./app-protocol").KnownHost} */ ({host: name, name})];
    }

    /** The one that's meant by a name alone, as a shortcut has. @param {string} name */
    known(name) {
        return this.named(name)[0];
    }

    /** What a list needs to have a host's name in its color. @param {string} name @returns {Choice["hue"]} */
    colored(name) {
        const color = settings.hostColors[name];
        return color ? {name: name || "This computer", color} : undefined;
    }

    /**
     * To go to a host, and a folder there.
     * @param {import("./app-protocol").KnownHost} at
     * @param {string} [dir]
     * @returns {Choice}
     */
    connect({host, name, wsl}, dir) {
        const by = wsl ? "WSL" : name && "SSH"; // this computer has no name but WSL's
        const place = {host, to: name, ...(dir && dir !== "~" ? {dir} : {})};
        return {group: "Connect to", hue: this.colored(name), text: `${name || "This computer"}${dir ? `:${dir}` : ""}`, detail: [by, this.on.opens].filter(Boolean).join(", "), run: () => this.on.open(place)};
    }
}

/** What to find in a conversation, for what was looked for in all: that, if it's in there as typed, or its longest word. @param {{text: string, typed: string}} found */
function sought({text, typed}) {
    return hasPhrase(text, typed) ? typed : typed.split(/\s+/).reduce((a, b) => b.length > a.length ? b : a);
}

const hasPhrase = (/** @type {string} */ text, /** @type {string} */ typed) => text.toLowerCase().includes(typed.toLowerCase());

/**
 * What a session is up to, as its tab would show it. How something ended is
 * only of interest if nobody was there to see.
 * @param {import("./app-protocol").Listed} s
 * @returns {import("./ui/tab-strip.js").TabLike["state"]}
 */
export function stateOf({activity, attached, since = 0}) {
    if (activity?.state === "working") return "busy";
    if (activity?.state === "blocked") return "asking";
    if (attached || (activity?.since ?? 0) < since) return "";
    return activity?.state === "done" ? "done" : activity?.state === "error" ? "failed" : "";
}
