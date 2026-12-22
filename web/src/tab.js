/**
 * A tab: a console, connected to a session of its own, and beside it a
 * panel, if one's open. Tabs not in front stay as they are,
 * unseen: the size their programs draw at, and where they're scrolled to.
 */
import {Client} from "./client.js";
import {Connection} from "./connection.js";
import {openFile} from "./opening.js";
import {PanelElement} from "./panel.js";
import {Places} from "./places.js";
import {VariablesElement} from "./variables.js";

/** @typedef {import("./app.js").Place} Place */

export class Tab {
    /**
     * @param {Place} place where its session is, or starts
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        this.place = place;
        this.owner = owner;
        /** The window's title for it. */
        this.title = "";
        /** @type {"" | "done" | "failed"} how a command ended that did since it was in front */
        this.unseen = "";
        /** Whether its shell has exited, or its session been left, and it's only here to say so. */
        this.left = false;
        /** @type {import("./session.js").Command<any> | undefined} the command it last saw running for a while */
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
                this.title = [...parts, "Console"].join(" - ");
                owner.changed();
            },
            note: (text) => owner.toast.show(text),
            openURL: (url) => owner.win.openURL(url),
            openFile: (uri) => {
                const note = openFile(this.session, uri, (uri, file) => owner.showFile(this, uri, file));
                if (note) owner.toast.show(note);
            },
        });
        this.client = client;
        this.session = client.session;
        this.view = client.view;
        this.view.connectingTo = place.to ?? "";
        this.places = new Places(this.session, () => this.place, owner.choices(this));

        this.el = document.createElement("div");
        this.el.className = "tab-page behind";
        this.el.role = "tabpanel";
        this.el.append(this.view);

        this.session.on("change", () => this.sessionChanged());
        this.view.addEventListener("selected", () => owner.changed());
        this.view.addEventListener("palette", () => owner.showPalette());
        this.view.addEventListener("newwindow", () => owner.act("newWindow"));
        // A new shell, where others may be waiting: the address says so.
        conn.addEventListener("update", (e) => {
            const u = /** @type {CustomEvent<import("./protocol").Update>} */ (e).detail;
            if (u.type === "hello" && !u.attached) this.places.listSessions();
        });
    }

    /**
     * What its shell's folder is called, after its machine's name if the
     * window has tabs on others; or till there is one, where it's starting.
     */
    get folder() {
        const {session, place} = this;
        if (session.dir) {
            const others = this.owner.tabs.some((t) => t.session.dir && t.session.host !== session.host);
            return others ? session.where(true) : session.short(session.dir).split("/").at(-1) || "/";
        }
        return place.to || (place.dir ?? "").split("/").at(-1) || "Console";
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

    /** Puts it in front, or behind the one that is. */
    setFront(/** @type {boolean} */ front) {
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
        if (this.panel && this.variables) this.panel.take(this.variables);
        else this.openPanel(new VariablesElement(this.session), true);
    }

    /** It's gone; its session is left, and ends soon unless something attaches to it. */
    dispose() {
        this.conn.leave();
        this.client.dispose();
        this.el.remove();
    }
}
