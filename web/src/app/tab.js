/**
 * A tab of the page, whatever is in it: a console (console-tab.js), or a
 * conversation with an agent (agent-tab.js); and beside that a panel, if one's
 * open. Here is what the page and its bars ask of any. Tabs not in front stay
 * as they are, unseen.
 */
import {NEW, beside, isRemote, openFile, openInVSCode, readFile} from "./app.js";
import {confirmed} from "../ui/confirm.js";
import {launched} from "./launch.js";
import {clickOpens, fileAt, positioned} from "../console/opening.js";
import {PanelElement} from "./panel.js";
import {forward, localPort, needsPort} from "./ports.js";
import {baseName, shortDir} from "../console/session.js";
import {settings} from "./settings-file.js";

/** @typedef {import("./app-protocol").Place} Place */

/**
 * What of its state is worth showing by the address, such as the repo's branch.
 * @typedef {object} Shown
 * @property {string} text
 * @property {string} [name] what it is
 * @property {string} [title] its tooltip, if that's more than its name
 * @property {Parameters<typeof import("../console/shell-icons.js").stateIcon>[0]["icon"]} [icon]
 * @property {import("../ui/menu.js").MenuElement} [menu] what else it could be, if that's the user's to say
 */

/** @abstract */
export class Tab {
    /**
     * @param {Place} place where it is, for another like it: after a reload, or in another window
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        this.place = place;
        this.owner = owner;
        /** @type {Tab | undefined} whose it is, if it only shows something of another's (view-tab.js) */
        this.from = undefined;
        /** What the window is called with it in front. */
        this.title = "";
        /** @type {"" | "done" | "failed"} how something ended that did since it was in front */
        this.unseen = "";
        /** Whether it's over, and only here to say so. */
        this.left = false;
        /** @type {PanelElement | null} */
        this.panel = null;

        this.el = document.createElement("div");
        this.el.className = "tab-page behind";
        this.el.role = "tabpanel";

        // Other links are the window's to open.
        const click = (/** @type {MouseEvent} */ e) => {
            const link = /** @type {Element} */ (e.target).closest("a.link");
            if (!(link instanceof HTMLAnchorElement) || e.button > 1) return;
            const file = link.matches(".file"); // which the browser wouldn't open
            if (!file && !this.elsewhere(link.href)) return;
            e.preventDefault();
            if (file) this.openFile(link.href);
            else this.openURL(link.href);
        };
        this.el.addEventListener("click", click);
        this.el.addEventListener("auxclick", click);
    }

    /** Where it is has changed. @param {Partial<Place>} place */
    at(place) {
        this.place = {...this.place, ...place};
    }

    /** Starts it, or goes back to where place says. @abstract */
    connect() {}

    /** Takes the focus, where one types. @abstract */
    focus() {}

    /** The folder it's in, on its host; "" till it's known. @abstract @returns {string} */
    get dir() {
        return "";
    }

    /** The user's home folder there. @abstract @returns {string} */
    get home() {
        return "";
    }

    /** Its host's own name, if the user is at another. @abstract @returns {string} */
    get host() {
        return "";
    }

    /** What its host says of itself. @abstract @returns {import("../console/protocol").Host} */
    get about() {
        return {type: "host"};
    }

    /**
     * @param {string} uri a file:// link in it
     * @param {import("../console/opening.js").Opener} [opener] if not what a click does
     */
    async openFile(uri, opener = this.opener(uri)) {
        const {owner, place: {host}} = this;
        if (opener === "panel") return owner.showFile(this, uri, readFile(host, uri));
        if (opener === "editor" && !this.about.editor) {
            owner.toast.show("Opening in VS Code…"); // it may have to connect first
            return openInVSCode(host, positioned(fileAt(uri))).catch((e) => owner.toast.show(`Couldn't open VS Code: ${e.message}`));
        }
        const {path, line, col} = fileAt(uri);
        owner.toast.show(`Opening ${positioned({path: baseName(path.replace(/(?<=.)\/$/, "")), line, col})}…`);
        const link = {uri, editor: opener === "editor"};
        try {
            const program = await openFile(host, link);
            if (!program) return;
            owner.toast.hide(); // it said it's opening
            if (await confirmProgram(program)) await openFile(host, {...link, program: true});
        } catch (e) {
            owner.toast.show(e instanceof Error ? e.message : String(e));
        }
    }

    /** The editor its files open in: the host's, or this computer's VS Code for another's that has none; or "". */
    get editor() {
        return this.about.editor || (launched().vscode && isRemote(this.place) ? "VS Code" : "");
    }

    /** What a click opens a file in. @param {string} uri */
    opener(uri) {
        return clickOpens({...this.about, editor: this.editor}, uri, settings.openFiles);
    }

    /** Its session's id, if it has one. @returns {string} */
    get id() {
        return "";
    }

    /** What's in it, in a few words. @abstract @returns {string} */
    get label() {
        return "";
    }

    /** And at length. @abstract @returns {string} */
    get description() {
        return "";
    }

    /** What it runs, for the folder it's in: a shell, or an agent. @abstract @returns {string} */
    get program() {
        return "";
    }

    /** @returns {import("../ui/tab-strip.js").TabLike["state"]} */
    get state() {
        return this.unseen;
    }

    /** @returns {import("../ui/tab-strip.js").TabLike["icon"]} */
    get icon() {
        return "console";
    }

    /** Whether its host can be reached: or it's trying ("busy"), or it's given up ("lost"). @returns {"" | "busy" | "lost"} */
    get reach() {
        return "";
    }

    /** Why it can't. @returns {string} */
    get why() {
        return "";
    }

    /** Why it hasn't started, if it couldn't. @returns {string} */
    get problem() {
        return "";
    }

    /** @returns {Shown[]} */
    get shown() {
        return [];
    }

    /** Whether it does something that can be stopped. @returns {boolean} */
    get running() {
        return false;
    }

    stop() {}

    /** Whether nothing is lost if it's closed. @returns {boolean} */
    get unused() {
        return true;
    }

    /** Whether another window can go on with it, by its place. @returns {boolean} */
    get movable() {
        return false;
    }

    /** Whether it's at a session that it can leave. @returns {boolean} */
    get attached() {
        return false;
    }

    /** Leaves its session to go on without it: then it's over (Page.ended). */
    detach() {}

    /** Whether it's doing that, and only waits for the host to say so. @returns {boolean} */
    get leaving() {
        return false;
    }

    /** The folders to offer before those used lately, to go to from here. @returns {string[]} */
    get ownDirs() {
        return [];
    }

    /** Whether there's such a folder, unless that can't be known now. @param {string} path @returns {Promise<boolean>} */
    async hasFolder(path) {
        return true;
    }

    /** The folders that what's typed may go on to. @param {string} typed @returns {Promise<string[]>} */
    async folders(typed) {
        return [];
    }

    /**
     * What it shows of its folder, if that's one of several there: a conversation.
     * @returns {{name: string, list: () => void} | null} list asks for the others again
     */
    get within() {
        return null;
    }

    /**
     * Goes to a conversation with an agent: where it is, if it goes on, as two
     * agents at one wouldn't know of each other; or in a tab of its own.
     * @param {{id: string, dir: string, title?: string, find?: string}} conversation find is what to find in it
     */
    goToConversation({id, dir, find}) {
        const {owner, place} = this, s = owner.places.sessions?.find((s) => s.agent === id && s.id !== this.id);
        if (s) owner.places.on.attach({...owner.places.sessionPlace(s), find});
        else owner.open(beside(place, {dir, agent: id, find}));
    }

    /** Opens one that's new, in its folder. */
    newConversation() {
        this.owner.open(beside(this.place, {dir: this.dir, agent: NEW}));
    }

    /** @param {string} path a folder, as typed */
    goTo(path) {}

    /** Where that opens, if not in this tab, as a list of folders says it: "new tab". */
    get goesIn() {
        return "";
    }

    /** Makes a change to its layout, with what's in view left there. @param {() => void} change @param {number} [y] */
    steady(change, y) {
        change();
    }

    /** Draws it so much larger than it's laid out. @param {number} by @param {number} y about where */
    magnify(by, y) {}

    /** What its folder is called; or till it's known, where it's starting. */
    get folder() {
        const {place} = this;
        if (this.dir) return baseName(this.short(this.dir));
        return place.to || (place.dir ?? "").split("/").at(-1) || "Console";
    }

    /** A folder there, with home as ~. @param {string} dir */
    short(dir) {
        return shortDir(dir, this.home);
    }

    /** Whether it's shown: in its pane. */
    get front() {
        return this.owner.fronts.some((t) => Object.is(t, this));
    }

    /** And whether it's the one with the focus. @returns {boolean} */
    get active() {
        return Object.is(this.owner.front, this);
    }

    /** Whether an address in it leads to its host, which isn't this computer. @param {string} url */
    elsewhere(url) {
        return isRemote(this.place) && needsPort(url);
    }

    /** @param {string} url a web page or an email address, in it or that a program there opens */
    async openURL(url) {
        const {win, toast, places} = this.owner;
        if (!this.elsewhere(url)) return win.openURL(url);
        try {
            const {address, note} = await forward(this.place, url);
            win.openURL(address);
            if (note) toast.show(note);
            const port = localPort(url);
            if (port) places.pages.set(port, url);
            places.listPorts();
        } catch (e) {
            toast.show(`Couldn't open ${url}: ${e instanceof Error ? e.message : e}`);
        }
    }

    /** Whether text can be found in it. */
    get finds() {
        return false;
    }

    /** @param {string} [text] what to find, if it's known */
    find(text) {}

    /** The settings have changed. */
    settle() {}

    /** The user closes it, whatever becomes of the window. */
    bye() {}

    /** Puts it in front, or behind the one that is. @param {boolean} front @param {boolean} [focus] */
    setFront(front, focus = true) {
        this.el.classList.toggle("behind", !front);
        if (!front) return;
        this.unseen = "";
        if (focus) this.focus();
    }

    /**
     * @param {import("./panel.js").Content} content beside what's open, or
     *     in place of the same, if that is
     * @param {boolean} focus whether it takes the focus
     */
    openPanel(content, focus) {
        if (this.owner.divides) return this.owner.beside(this, content, focus);
        if (!this.panel) {
            this.panel = new PanelElement(() => this.closePanel());
            this.el.append(this.panel);
        }
        this.panel.add(content);
        if (focus) this.panel.updateComplete.then(() => content.focus());
        this.owner.changed();
    }

    closePanel() {
        if (this.panel?.contains(document.activeElement)) this.focus();
        this.panel?.remove();
        this.panel = null;
        this.owner.changed();
    }

    /** It's gone. */
    dispose() {
        this.el.remove();
    }
}

/**
 * Asks whether to open a program that a link in output names, by its own name:
 * the link's text could be any.
 * @param {string} path
 */
function confirmProgram(path) {
    // Nor may what can't be seen in a name have it look like another.
    const seen = path.replace(/\p{C}/gu, "\u{fffd}");
    return confirmed({title: `Open “${seen.split("/").at(-1)}”?`, text: "This is a program, and opening it could run it.", detail: seen, action: "Open"});
}
