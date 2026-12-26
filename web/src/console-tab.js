/**
 * A tab with a console, connected to a session of its own. Not in front, it
 * stays as it is: the size its programs draw at, and where it's scrolled to.
 */
import {openFile, readFile} from "./app.js";
import {Client} from "./client.js";
import {confirmProgram} from "./confirm.js";
import {Connection} from "./connection.js";
import {clickOpens, fileAt, positioned} from "./opening.js";
import {baseName} from "./session.js";
import {Tab} from "./tab.js";
import {VariablesElement} from "./variables.js";

/** @typedef {import("./app.js").Place} Place */

export class ConsoleTab extends Tab {
    /**
     * @param {Place} place where its session is, or starts
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        super(place, owner);
        /** @type {import("./session.js").Command<any> | undefined} the command it last saw running for a while */
        this.ran = undefined;

        const conn = new Connection(() => this.place);
        this.conn = conn;
        const client = new Client(conn, {
            showing: (session) => {
                this.at({session});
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
        });
        this.client = client;
        this.session = client.session;
        this.view = client.view;
        this.view.connectingTo = place.to ?? "";
        this.view.refers = true;
        this.el.append(this.view);

        this.session.on("change", () => this.sessionChanged());
        this.view.addEventListener("selected", () => owner.changed());
        this.view.addEventListener("palette", () => owner.showPalette());
        this.view.addEventListener("newwindow", () => owner.act("newWindow"));
        // A shell, where others may be waiting, or one left to wait: the
        // sessions button says how many do; and a new tab may have another shell.
        conn.addEventListener("update", (e) => {
            const u = /** @type {CustomEvent<import("./protocol").Update>} */ (e).detail;
            if (u.type === "hello" || u.type === "gone") owner.places.refresh();
        });
    }

    connect() {
        this.conn.connect();
    }

    focus() {
        this.view.focusInput();
    }

    get dir() {
        return this.session.dir;
    }

    get home() {
        return this.session.home;
    }

    get host() {
        return this.session.host;
    }

    get id() {
        return this.session.id;
    }

    /** The folder, and what's there: the shell, or what has run in it for a while. */
    get label() {
        const {session} = this;
        const program = session.running?.slow ? session.foreground : session.shellName;
        return [this.folder, program].filter(Boolean).join(" - ");
    }

    get description() {
        const {session} = this;
        const running = session.running?.slow ? session.running.input : "";
        return [session.where(), running, session.shellName].filter(Boolean).join("\n");
    }

    /** @returns {import("./tab-strip.js").TabLike["state"]} */
    get state() {
        const {session} = this;
        const c = session.running;
        if (c?.slow && session.prompting) return "asking";
        // One that reads keys, or lines in an editor of its own, waits for
        // the user more than it works: vim, a REPL.
        if (c?.slow && !session.raw && !session.mode.lineEditor) return "busy";
        return this.unseen;
    }

    get program() {
        return this.session.shellName;
    }

    get reach() {
        const {is} = this.session.state;
        // Here, a shell starts at once.
        return is === "away" || is === "starting" && this.owner.places.remote ? "busy" : is === "lost" ? "lost" : "";
    }

    get why() {
        return this.session.why;
    }

    get problem() {
        const {state} = this.session;
        return state.is === "starting" ? state.problem ?? "" : "";
    }

    get shown() {
        return [...this.client.modes.map((text) => ({text})), ...this.session.status];
    }

    get running() {
        return Boolean(this.session.running);
    }

    stop() {
        this.session.stop();
    }

    get unused() {
        return !this.session.id || this.session.ended || this.client.unused;
    }

    get movable() {
        return Boolean(this.session.id);
    }

    get recentDirs() {
        const {session} = this;
        return [...session.commandList.map((c) => c.dir).reverse(), session.home];
    }

    /** @param {string} typed */
    folders(typed) {
        return this.session.folders(typed);
    }

    /** @param {string} path */
    goTo(path) {
        const {session, owner: {toast}} = this;
        if (!session.ready) toast.show("There's no shell here to go to a folder");
        else if (session.running) toast.show("The folder can't change while a command runs");
        else session.goTo(path);
    }

    /** @param {() => void} change @param {number} [y] */
    steady(change, y) {
        this.view.scroller.steady(change, y);
    }

    /** @param {number} by @param {number} y */
    magnify(by, y) {
        this.view.scroller.magnify(by, y);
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
     * @param {import("./opening.js").Opener} [opener] if not what a click does
     */
    async openFile(uri, opener = clickOpens(this.session, uri)) {
        const {owner, place: {host}} = this;
        if (opener === "panel") return owner.showFile(this, uri, readFile(host, uri));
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

    /** @param {boolean} front */
    setFront(front) {
        super.setFront(front);
        if (front) this.view.finder.highlight();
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
        super.dispose();
    }
}
