/**
 * A tab: a console, connected to a session of its own, and beside it a panel,
 * if one's open. Tabs not in front stay as they are, unseen: the size their
 * programs draw at, and where they're scrolled to.
 */
import {isRemote, openFile, openInVSCode, readFile} from "./app.js";
import {Client} from "../console/client.js";
import {confirmed} from "../ui/confirm.js";
import {Connection} from "./connection.js";
import {launched} from "./launch.js";
import {clickOpens, fileAt, positioned} from "../console/opening.js";
import {PanelElement} from "./panel.js";
import {forward, localPort, needsPort} from "./ports.js";
import {baseName} from "../console/session.js";
import {settings} from "./settings-file.js";
import {VariablesElement} from "../console/variables.js";

/** @typedef {import("./app-protocol").Place} Place */

export class Tab {
    /**
     * @param {Place} place where its session is, or starts
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        this.place = place;
        this.owner = owner;
        this.title = "";
        /** @type {"" | "done" | "failed"} how a command ended that did since it was in front */
        this.unseen = "";
        /** Whether its shell has exited, or its session been left, and it's only here to say so. */
        this.left = false;
        /** @type {import("../console/session.js").Command<any> | undefined} the command it last saw running for a while */
        this.ran = undefined;
        /** @type {PanelElement | null} */
        this.panel = null;

        const conn = new Connection(() => this.place);
        this.conn = conn;
        const client = new Client(conn, {
            showing: (session) => {
                this.place = {...this.place, session};
                owner.changed();
            },
            close: () => owner.ended(this),
            title: (parts) => {
                this.title = [...parts, "Raggedy Console"].join(" - ");
                owner.changed();
            },
            note: (text) => owner.toast.show(text),
            openURL: (url) => void this.openURL(url),
            openFile: (uri) => this.openFile(uri),
            copy: (text) => owner.win.copy(text),
        });
        this.client = client;
        this.session = client.session;
        this.view = client.view;
        this.view.connectingTo = place.to ?? "";

        this.el = document.createElement("div");
        this.el.className = "tab-page behind";
        this.el.role = "tabpanel";
        this.el.append(this.view);

        // Other links are the window's to open.
        const click = (/** @type {MouseEvent} */ e) => {
            const link = /** @type {Element} */ (e.target).closest("a.link.web");
            if (!(link instanceof HTMLAnchorElement) || e.button > 1 || !this.elsewhere(link.href)) return;
            e.preventDefault();
            this.openURL(link.href);
        };
        this.view.addEventListener("click", click);
        this.view.addEventListener("auxclick", click);

        this.session.on("change", () => this.sessionChanged());
        this.view.addEventListener("selected", () => owner.changed());
        this.view.addEventListener("palette", () => owner.showPalette());
        this.view.addEventListener("newwindow", () => owner.act("newWindow"));
        // A shell, where others may be waiting, or one left to wait: the
        // sessions button says how many do; and a new tab may have another shell.
        conn.addEventListener("update", (e) => {
            const u = /** @type {CustomEvent<import("../console/protocol").Update>} */ (e).detail;
            if (u.type === "hello") this.runFirst();
            if (u.type === "hello" || u.type === "gone") owner.places.refresh();
            // One that went to another folder may have only passed through this one.
            if (u.type === "exit" && this.session.find(u.id)?.dir === u.dir) owner.places.useFolder(this.session.short(u.dir));
        });
    }

    /** Runs the command it's to start with, once: its place, by which it may be opened again, is without it then. */
    runFirst() {
        const {run} = this.place;
        if (!run) return;
        this.place = {...this.place, run: undefined};
        this.session.run(run);
    }

    /** Has its shell go to a folder. @param {string} path */
    goTo(path) {
        const {session, owner: {toast}} = this;
        if (!session.ready) toast.show("No shell is running here");
        else if (session.running) toast.show("Can't change folders while a command is running");
        else session.goTo(path);
    }

    /** What its shell's folder is called; or till there is one, where it's starting. */
    get folder() {
        const {session, place} = this;
        if (session.dir) return baseName(session.short(session.dir));
        return place.to || (place.dir ?? "").split("/").at(-1) || "Console";
    }

    get label() {
        return this.session.dir ? this.session.label : this.folder;
    }

    get description() {
        const {session} = this;
        const running = session.running?.slow ? session.running.input : "";
        return [session.where(), running, session.shellName].filter(Boolean).join("\n");
    }

    /** What its tab shows it is. @returns {import("../ui/tab-strip.js").TabLike["icon"]} */
    get icon() {
        return "console";
    }

    /** @returns {import("../ui/tab-strip.js").TabLike["state"]} */
    get state() {
        const {session} = this;
        const c = session.running;
        if (c?.slow && session.prompting) return "asking";
        // One that reads keys, or lines in an editor of its own, waits for
        // the user more than it works: vim, a REPL.
        if (c?.slow && !session.raw && !session.mode.lineEditor) return "busy";
        return this.unseen;
    }

    get front() {
        return this.owner.front === this;
    }

    sessionChanged() {
        const c = this.session.running;
        if (c?.slow) this.ran = c;
        else if (this.ran?.done) {
            if (!this.front) this.unseen = this.ran.exitCode ? "failed" : "done";
            this.ran = undefined;
        }
        this.owner.changed();
    }

    /**
     * @param {string} uri a file:// link in its output
     * @param {import("../console/opening.js").Opener} [opener] if not what a click does
     */
    async openFile(uri, opener = this.opener(uri)) {
        const {owner, place: {host}} = this;
        if (opener === "panel") return owner.showFile(this, uri, readFile(host, uri));
        if (opener === "editor" && !this.session.editor) {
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
        return this.session.editor || (launched().vscode && isRemote(this.place) ? "VS Code" : "");
    }

    /** What a click opens a file in. @param {string} uri */
    opener(uri) {
        const {session: {desktop, scripts}, editor} = this;
        return clickOpens({desktop, scripts, editor}, uri, settings.openFiles);
    }

    /** Whether an address in its output leads to its host, which isn't this computer. @param {string} url */
    elsewhere(url) {
        return isRemote(this.place) && needsPort(url);
    }

    /** @param {string} url a web page or an email address, in its output or that a program there opens */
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

    /** Puts it in front, or behind the one that is. @param {boolean} front */
    setFront(front) {
        this.el.classList.toggle("behind", !front);
        if (!front) return;
        this.unseen = "";
        this.view.finder.highlight();
        this.view.focusInput();
    }

    /**
     * @param {import("./panel.js").Content} content beside what's open, or
     *     in place of the same, if that is
     * @param {boolean} focus whether it takes the focus
     */
    openPanel(content, focus) {
        if (!this.panel) {
            this.panel = new PanelElement(() => this.closePanel());
            this.el.append(this.panel);
        }
        this.panel.add(content);
        if (focus) this.panel.updateComplete.then(() => content.focus());
        this.owner.changed();
    }

    closePanel() {
        if (this.panel?.contains(document.activeElement)) this.view.focusInput();
        this.panel?.remove();
        this.panel = null;
        this.owner.changed();
    }

    get variables() {
        return this.panel?.contents.find((c) => c instanceof VariablesElement);
    }

    toggleVariables() {
        if (this.variables) this.panel?.take(this.variables);
        else this.openPanel(new VariablesElement(this.session), true);
    }

    /** It's gone; its session is left, and ends soon unless something attaches to it. */
    dispose() {
        this.conn.leave();
        this.client.dispose();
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
