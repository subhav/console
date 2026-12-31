/**
 * A tab with a conversation with a coding agent, in a folder: a new one, or
 * one there has been. The agent is a session, as a shell is, and can be left to
 * go on without the tab. It keeps its conversations, so that the tab can come
 * back to one after that has ended, too.
 */
import {Agent} from "./agent.js";
import {shellToRead} from "./agent-files.js";
import {NEW, beside, sameHost} from "./app.js";
import {keepFromBrowser, textSelected} from "./browser-keys.js";
import {Connection} from "./connection.js";
import {ConsoleTab} from "./console-tab.js";
import {bindings} from "./keymap.js";
import {MAC, dispatch} from "./keys.js";
import {Tab} from "./tab.js";
import {ago} from "./time.js";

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
        /** Whether it worked when it last changed. */
        this.worked = false;
        /** @type {Promise<import("./agent-view.js").AgentElement>} */
        this.view = import("./agent-view.js").then(({AgentElement}) => {
            const view = new AgentElement(this.agent, {note: (text) => owner.toast.show(text), beside: (content) => this.openPanel(content, true), openURL: (url) => this.openURL(url), open: (past) => this.open(past), shell: () => this.shell});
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
     * Shows a conversation there has been: where it is, if it goes on, as two
     * agents at one wouldn't know of each other. It's in this tab only if
     * nothing else is.
     * @param {import("./agent.js").Past} past
     */
    open(past) {
        const {agent, owner: {places}} = this, s = this.sessionOf(past);
        if (s && (s.attached || !agent.unused)) places.on.attach(places.sessionPlace(s));
        else if (s) agent.join(s.id);
        else if (agent.unused) agent.open(past);
        else this.owner.open(beside(this.place, {dir: this.dir, agent: past.sessionId}));
    }

    /** The session, other than this one, that a conversation goes on in. @param {import("./agent.js").Past} past */
    sessionOf(past) {
        return this.owner.places.sessions?.find((s) => s.agent === past.sessionId && s.id !== this.id);
    }

    get within() {
        const {agent, goesIn} = this, group = `Conversations in ${this.short(this.dir)}`;
        return {
            name: agent.called,
            list: () => void agent.list(),
            choices: () => [
                ...agent.recent.filter((past) => past.sessionId !== agent.id).map((past) => ({
                    group, id: past.sessionId, text: past.title || "Untitled", detail: past.updatedAt ? ago(Date.parse(past.updatedAt)) : "",
                    opens: this.sessionOf(past)?.attached ? "" : goesIn, run: () => this.open(past),
                })),
                ...agent.unused ? [] : [{group, text: "New conversation", opens: goesIn, run: () => this.goTo(this.dir)}],
            ],
        };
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

    /** @returns {import("./tab-strip.js").TabLike["state"]} */
    get state() {
        const {agent} = this;
        return agent.conversation.asks ? "asking" : agent.state === "working" ? "busy" : this.unseen;
    }

    /** @returns {import("./tab-strip.js").TabLike["icon"]} */
    get icon() {
        return "agent";
    }

    get running() {
        return this.agent.state === "working";
    }

    get finds() {
        return true;
    }

    async find() {
        (await this.view).finder.show();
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
        this.at({dir: agent.dir, agent: agent.id || NEW, session: agent.session || undefined});
        this.title = [this.label, this.host, "Raggedy Console"].filter(Boolean).join(" - ");
        owner.changed();
    }

    /** The console's keys that suit a conversation, wherever the focus is. @param {KeyboardEvent} e */
    key = (e) => {
        if (e.isComposing || !this.active) return;
        dispatch(e, bindings("everywhere", {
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
