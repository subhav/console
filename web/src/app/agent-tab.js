/**
 * A tab with a conversation with a coding agent, in a folder: a new one, or
 * one there has been. The agent is a session, as a shell is, and can be left to
 * go on without the tab. It keeps its conversations, so that the tab can come
 * back to one after that has ended, too.
 */
import {Agent} from "../agent/agent.js";
import {shellToRead} from "../agent/files.js";
import {NEW, beside, findFolders, sameHost} from "./app.js";
import {keepFromBrowser, textSelected} from "../console/browser-keys.js";
import {Connection} from "./connection.js";
import {ConsoleTab} from "./console-tab.js";
import {KEYMAP} from "../console/keymap.js";
import {MAC, bindings, dispatch} from "../ui/keys.js";
import {MenuElement} from "../ui/menu.js";
import {settings} from "./settings-file.js";
import {Tab} from "./tab.js";

export class AgentTab extends Tab {
    /**
     * @param {import("./app-protocol").Place} place
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        super(place, owner);
        const {host} = place;
        this.agent = new Agent((agent) => new Connection(() => ({host, dir: agent.dir, session: agent.session, agent: agent.id || NEW})),
            place.dir ?? "", place.agent === NEW ? "" : place.agent, place.session);
        this.agent.addEventListener("left", () => owner.ended(this));
        this.agent.addEventListener("change", () => this.changed());
        this.agent.addEventListener("listed", (e) => {
            const {sessions, dir} = /** @type {CustomEvent<{sessions: import("../agent/agent.js").Past[], dir?: string}>} */ (e).detail;
            void owner.places.keepListed(this, sessions, dir);
        });
        /** Whether it worked when it last changed. */
        this.worked = false;
        /** What there is to choose from of how it works, under that in the address. */
        this.modes = new MenuElement(() => this.mode?.choices.map((c) => ({text: c.name, asWritten: true, checked: c.value === this.mode?.value, run: () => {
            this.agent.set(this.mode?.id ?? "", c.value);
            void this.focus();
        }})) ?? []);
        this.el.append(this.modes);
        /** @type {Promise<import("../agent/view.js").AgentElement>} */
        this.view = import("../agent/view.js").then(({AgentElement}) => {
            const view = new AgentElement(this.agent, {note: (text) => owner.toast.show(text), beside: (content) => this.openPanel(content, true), openURL: (url) => this.openURL(url), open: (past) => this.goToConversation({id: past.sessionId, dir: past.cwd, title: past.title ?? ""}), settings: ["model", "thought_level"], shell: () => this.shell});
            this.el.append(view);
            return view;
        });
        addEventListener("keydown", this.key, true);
        addEventListener("keydown", this.browserKey);
        owner.addEventListener("update", this.redraw);
    }

    /** The page has changed: which shell is beside it, for one. */
    redraw = () => {
        if (this.front) this.view.then((v) => v.requestUpdate());
    };

    connect() {
        this.agent.connect();
    }

    async focus() {
        const view = await this.view;
        await view.updateComplete;
        if (this.active) view.focus();
    }

    /**
     * In this tab, if nothing else is.
     * @param {{id: string, dir: string, title?: string, find?: string}} conversation
     */
    goToConversation(conversation) {
        const {id, dir, title, find} = conversation, {agent, owner: {places}} = this, s = places.sessions?.find((s) => s.agent === id);
        if (!agent.unused || s?.attached || this.short(dir) !== this.short(this.dir)) return super.goToConversation(conversation);
        if (s) agent.join(s.id);
        else agent.open({sessionId: id, cwd: this.dir, title});
        this.at({find});
    }

    get within() {
        const {agent} = this;
        return {name: agent.called, list: () => void agent.list()};
    }

    /** The shell in the other pane, if it's on the same host, for the agent to read. */
    get shell() {
        const other = this.front && this.owner.fronts.find((t) => t instanceof ConsoleTab && sameHost(t.place, this.place));
        if (!(other instanceof ConsoleTab) || !other.session.ready || !other.session.log) return null;
        const {session} = other;
        return shellToRead(`${session.shellName} in ${session.short(session.dir)}`, `${session.log} ${session.id}`);
    }

    get id() {
        return this.agent.session;
    }

    get dir() {
        return this.agent.dir;
    }

    get home() {
        return this.agent.home;
    }

    get host() {
        return this.agent.host;
    }

    get about() {
        return this.agent.about;
    }

    get label() {
        return `${this.agent.called} - ${this.program}`;
    }

    get description() {
        return [this.agent.called, this.short(this.dir), this.program].filter(Boolean).join("\n");
    }

    get program() {
        return this.agent.name;
    }

    /** @returns {import("../ui/tab-strip.js").TabLike["state"]} */
    get state() {
        const {agent} = this;
        return agent.conversation.asks ? "asking" : agent.state === "working" ? "busy" : this.unseen;
    }

    /** @returns {import("../ui/tab-strip.js").TabLike["icon"]} */
    get icon() {
        return "agent";
    }

    get running() {
        return this.agent.state === "working";
    }

    /** What it may do by itself, if there's a choice. */
    get mode() {
        return this.agent.settings.find((s) => s.kind === "mode" && s.choices.length > 1);
    }

    /** @returns {import("./tab.js").Shown[]} */
    get shown() {
        /** @type {import("./tab.js").Shown[]} */
        const parts = this.agent.status.filter((st) => settings.status.includes(st.name));
        const {mode} = this, now = mode?.choices.find((c) => c.value === mode.value);
        if (mode && now) parts.push({name: mode.name, text: now.name, icon: "shield", title: [mode.name, now.about].filter(Boolean).join(": "), menu: this.modes});
        return parts;
    }

    get finds() {
        return true;
    }

    /** @param {string} [text] */
    async find(text) {
        (await this.view).finder.show(text);
    }

    async stop() {
        (await this.view).stop();
    }

    /** One that's only been looked at is still there to look at. */
    get unused() {
        return !this.agent.id;
    }

    get movable() {
        return Boolean(this.id);
    }

    get reach() {
        return this.agent.away ? "busy" : "";
    }

    get attached() {
        return this.agent.live && Boolean(this.id);
    }

    get leaving() {
        return this.agent.leaving;
    }

    detach() {
        this.agent.detach();
    }

    bye() {
        this.agent.bye();
    }

    /** Those with conversations. */
    get ownDirs() {
        return this.agent.dirs;
    }

    /** A conversation stays in its folder: in another, there's another. @param {string} path */
    goTo(path) {
        const dir = /^[~/]/.test(path) ? path : `${this.dir}/${path}`;
        if (this.agent.unused) this.agent.goTo(dir);
        else this.owner.open(beside(this.place, {dir, agent: NEW}));
    }

    /** @param {string} typed */
    folders(typed) {
        return findFolders(this.place.host, this.dir, typed);
    }

    get goesIn() {
        return this.agent.unused ? "" : "new tab";
    }

    /** @param {boolean} front @param {boolean} [focus] */
    setFront(front, focus) {
        super.setFront(front, focus);
        if (front) this.view.then((v) => v.finder.highlight());
    }

    changed() {
        const {agent, owner} = this;
        const works = agent.state === "working";
        if (this.worked && !works && !this.front) this.unseen = agent.problem ? "failed" : "done";
        this.worked = works;
        if (this.place.find && agent.id && agent.state === "ready") { // all of it is there
            void this.find(this.place.find);
            this.at({find: undefined});
        }
        this.at({dir: agent.dir, agent: agent.id || NEW, session: agent.session || undefined});
        this.title = [this.label, this.host, "Raggedy Console"].filter(Boolean).join(" - ");
        owner.changed();
    }

    /** The console's keys that suit a conversation, wherever the focus is. @param {KeyboardEvent} e */
    key = (e) => {
        if (e.isComposing || !this.active) return;
        dispatch(e, bindings(KEYMAP.everywhere, {
            palette: () => this.owner.showPalette(),
            newWindow: (e) => void (e.repeat || this.owner.act("newWindow")),
            find: () => void this.find(),
            findNext: () => void this.view.then((v) => v.finder.again(1)),
            findPrevious: () => void this.view.then((v) => v.finder.again(-1)),
            // Off a Mac, that's Copy's too.
            interrupt: (e) => !MAC && textSelected(e) || !this.running ? false : void this.stop(),
            copy: () => void document.execCommand("copy"),
            stop: () => void this.stop(),
            previousCommand: () => void this.view.then((v) => v.toTurn(-1)),
            nextCommand: () => void this.view.then((v) => v.toTurn(1)),
            backToPrompt: () => void this.view.then((v) => v.toPrompt()),
        }));
    };

    /** @param {KeyboardEvent} e */
    browserKey = (e) => {
        if (this.active) keepFromBrowser(e);
    };

    /** @param {() => void} change */
    steady(change) {
        change();
        this.view.then((v) => v.follow());
    }

    dispose() {
        removeEventListener("keydown", this.key, true);
        removeEventListener("keydown", this.browserKey);
        this.owner.removeEventListener("update", this.redraw);
        this.view.then((v) => v.dispose());
        super.dispose();
    }
}
