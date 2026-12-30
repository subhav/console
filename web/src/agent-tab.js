/**
 * A tab with a conversation with a coding agent, in a folder: a new one, or
 * one there has been. The agent itself runs only as long as the tab is there;
 * it keeps its conversations, and so the tab can come back to one.
 */
import {Agent} from "./agent.js";
import {NEW, beside, connectAgent} from "./app.js";
import {keepFromBrowser, textSelected} from "./browser-keys.js";
import {bindings} from "./keymap.js";
import {MAC, dispatch} from "./keys.js";
import {Tab} from "./tab.js";

export class AgentTab extends Tab {
    /**
     * @param {import("./app.js").Place} place
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        super(place, owner);
        this.agent = new Agent((dir) => connectAgent(place, dir), place.dir ?? "", place.agent === NEW ? "" : place.agent);
        this.agent.addEventListener("change", () => this.changed());
        /** Whether it worked when it last changed. */
        this.worked = false;
        /** @type {Promise<import("./agent-view.js").AgentElement>} */
        this.view = import("./agent-view.js").then(({AgentElement}) => {
            const view = new AgentElement(this.agent, {note: (text) => owner.toast.show(text), beside: (content) => this.openPanel(content, true), openURL: (url) => this.openURL(url)});
            this.el.append(view);
            return view;
        });
        addEventListener("keydown", this.key, true);
        addEventListener("keydown", this.browserKey);
    }

    connect() {
        this.agent.connect();
    }

    async focus() {
        const view = await this.view;
        await view.updateComplete;
        if (this.active) view.focus();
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
        return agent.asks ? "asking" : agent.state === "working" ? "busy" : this.unseen;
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

    /** Not while it works: it would be stopped. */
    get movable() {
        return !this.running;
    }

    get recentDirs() {
        return [...this.agent.dirs, this.home];
    }

    /** A conversation stays in its folder: in another, there's another. @param {string} path */
    goTo(path) {
        const dir = /^[~/]/.test(path) ? path : `${this.dir}/${path}`;
        if (this.agent.unused) this.agent.goTo(dir);
        else this.owner.open(beside(this.place, {dir, agent: NEW}));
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
        this.at({dir: agent.dir, agent: agent.id || NEW});
        this.title = `${this.label} - Raggedy Console`;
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
        this.view.then((v) => v.dispose());
        super.dispose();
    }
}
