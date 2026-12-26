/**
 * A tab: a console, connected to a session of its own, and beside it a panel,
 * if one's open. Tabs not in front stay as they are, unseen: the size their
 * programs draw at, and where they're scrolled to.
 */
import {Client} from "./client.js";
import {Connection} from "./connection.js";

/** @typedef {import("./app.js").Place} Place */

export class Tab {
    /**
     * @param {Place} place where its session is, or starts
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        this.place = place;
        this.owner = owner;
        this.title = "";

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
            openFile() {},
        });
        this.client = client;
        this.session = client.session;
        this.view = client.view;
        this.view.connectingTo = place.to ?? "";

        this.el = document.createElement("div");
        this.el.className = "tab-page behind";
        this.el.role = "tabpanel";
        this.el.append(this.view);

        this.session.on("change", () => this.sessionChanged());
        this.view.addEventListener("selected", () => owner.changed());
    }

    get front() {
        return this.owner.front === this;
    }

    sessionChanged() {
        this.owner.changed();
    }

    /** Puts it in front, or behind the one that is. @param {boolean} front */
    setFront(front) {
        this.el.classList.toggle("behind", !front);
        if (!front) return;
        this.view.finder.highlight();
        this.view.focusInput();
    }

    /** It's gone; its session is left, and ends soon unless something attaches to it. */
    dispose() {
        this.conn.leave();
        this.client.dispose();
        this.el.remove();
    }
}
