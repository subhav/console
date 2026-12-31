/**
 * A tab with a console, connected to a session of its own. Not in front, it
 * stays as it is: the size its programs draw at, and where it's scrolled to.
 */
import {Client} from "./client.js";
import {Connection} from "./connection.js";
import {statusIn, trying} from "./settings-file.js";
import {Tab} from "./tab.js";
import {VariablesElement} from "./variables.js";
import {ViewTab} from "./view-tab.js";

/** @typedef {import("./app-protocol").Place} Place */

export class ConsoleTab extends Tab {
    /**
     * @param {Place} place where its session is, or starts
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        super(place, owner);
        /** @type {import("./session.js").Command<any> | undefined} the command it last saw running for a while */
        this.ran = undefined;
        /** @type {import("./protocol").Activity["state"]} what a program last said it was doing */
        this.said = undefined;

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
            copy: (text) => owner.win.copy(text),
        });
        this.client = client;
        this.session = client.session;
        this.view = client.view;
        this.view.connectingTo = place.to ?? "";
        this.el.append(this.view);

        this.session.on("change", () => this.sessionChanged());
        this.view.addEventListener("selected", () => owner.changed());
        this.view.addEventListener("palette", () => owner.showPalette());
        this.view.addEventListener("newwindow", () => owner.act("newWindow"));
        this.settle();
        // A shell, where others may be waiting, or one left to wait: the
        // sessions button says how many do; and a new tab may have another shell.
        conn.addEventListener("update", (e) => {
            const u = /** @type {CustomEvent<import("./protocol").Update>} */ (e).detail;
            if (u.type === "hello") this.runFirst();
            if (u.type === "hello" || u.type === "gone") owner.places.refresh();
            // One that went to another folder may have only passed through this one.
            if (u.type === "exit" && this.session.find(u.id)?.dir === u.dir) owner.places.useFolder(this.short(u.dir));
        });
    }

    connect() {
        this.conn.connect();
    }

    /** Runs the command it's to start with, once: its place, by which it may be opened again, is without it then. */
    runFirst() {
        const {run} = this.place;
        if (!run) return;
        this.at({run: undefined});
        this.session.run(run);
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
        // What a program says itself is surer than how it looks.
        const {state} = session.activity;
        if (state === "blocked") return "asking";
        if (state === "working") return "busy";
        if (state) return this.unseen;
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
        return [...this.client.modes.map((text) => ({text})), ...this.session.status.filter((st) => statusIn("bar").includes(st.name))];
    }

    get finds() {
        return true;
    }

    find() {
        this.view.finder.show();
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

    get attached() {
        return this.session.ready && Boolean(this.id);
    }

    get leaving() {
        return this.session.leaving === "detach";
    }

    detach() {
        this.session.detach();
    }

    /** The repo's top folder. */
    get ownDirs() {
        return [this.session.root];
    }

    /** @param {string} path */
    hasFolder(path) {
        return this.session.hasFolder(path);
    }

    /** @param {string} typed */
    folders(typed) {
        return this.session.folders(typed);
    }

    /** @param {string} path */
    goTo(path) {
        const {session, owner: {toast}} = this;
        if (!session.ready) toast.show("No shell is running here");
        else if (session.running) toast.show("Can't change folders while a command is running");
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
        const {running: c, activity: {state}} = this.session;
        if (state !== this.said) {
            this.said = state;
            if (!this.front && (state === "done" || state === "error")) this.unseen = state === "done" ? "done" : "failed";
        }
        if (c?.slow) this.ran = c;
        else if (this.ran?.done) {
            if (!this.front) this.unseen = this.ran.exitCode ? "failed" : "done";
            this.ran = undefined;
        }
        this.owner.changed();
    }

    get about() {
        return this.session.about;
    }

    settle() {
        this.view.refers = trying("agents");
        this.view.explains = trying("manual");
        this.view.promptShows = statusIn("prompt");
        this.view.requestUpdate();
    }

    bye() {
        this.conn.bye();
    }

    /** @param {boolean} front @param {boolean} [focus] */
    setFront(front, focus) {
        super.setFront(front, focus);
        if (front) this.view.finder.highlight();
    }

    get variables() {
        return this.panel?.contents.find((c) => c instanceof VariablesElement);
    }

    /** Or the tab they're in. */
    get variablesTab() {
        return this.owner.tabs.find((t) => t instanceof ViewTab && t.from === this && t.content instanceof VariablesElement);
    }

    toggleVariables() {
        if (this.variables) this.panel?.take(this.variables);
        else if (this.variablesTab) this.owner.remove(this.variablesTab);
        else this.openPanel(new VariablesElement(this.session), true);
    }

    /** It's gone; its session is left, and ends soon unless something attaches to it. */
    dispose() {
        this.conn.leave();
        this.client.dispose();
        super.dispose();
    }
}
