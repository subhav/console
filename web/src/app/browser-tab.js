/**
 * The page in a browser's tab: one console, with a status bar under it. The
 * browser has the rest: tabs; and an address, which is the folder, after the
 * # (#~/src/console), so that its back and forward go through the folders
 * the shell has been in, and one may be typed there.
 */
import {beside} from "./app.js";
import {ConsoleTab} from "./console-tab.js";
import {LeftElement} from "./left.js";
import {Page} from "./page.js";
import {Pane} from "./pane.js";
import {StatusElement} from "./status.js";
import {showFile} from "../console/file-tab.js";

/** @typedef {import("./page.js").Tab} Tab */

export class BrowserTab extends Page {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        super(win);
        this.status = new StatusElement(this.places, () => this.showPalette());
        this.address = new Address((dir) => {
            const session = this.front instanceof ConsoleTab && this.front.session;
            if (!session || !session.ready) return false;
            if (session.running) this.toast.show("The folder can't change while a command runs");
            else session.goTo(dir);
            return !session.running;
        });
    }

    start() {
        super.start();
        document.body.append(this.status);
    }

    newPane() {
        return new Pane();
    }

    /** @param {import("./app-protocol").Place} place */
    add(place) {
        const tab = super.add(place);
        if (!(tab instanceof ConsoleTab)) return tab;
        const {session, view} = tab;
        // Alt-Left and right are the browser's back and forward, too.
        view.move = (back) => this.address.move(back) || session.move(back);
        // A command may have gone to another folder. Asked to go to one, the
        // shell says where it is, there or not ("dir"), or why not ("error").
        tab.conn.addEventListener("update", (e) => {
            const u = /** @type {CustomEvent<import("../console/protocol").Update>} */ (e).detail;
            const dir = session.short(session.dir);
            if (tab === this.front && dir && (dir !== this.address.dir || u.type === "dir" || u.type === "error")) this.address.at(dir);
        });
        return tab;
    }

    /** @param {Tab} front */
    update(front) {
        super.update(front);
        this.status.tab = front;
        this.status.requestUpdate();
    }

    /** @param {import("./app-protocol").Place} place */
    open(place) {
        this.win.open(place);
    }

    /**
     * The browser closes a tab for its page only if nothing has been shown
     * in it before, not even another folder. Otherwise it stays, with what
     * was done, and what one may do next.
     * @param {Tab} tab
     */
    ended(tab) {
        this.win.close();
        tab.left = true;
        tab.closePanel();
        const {place, dir} = tab;
        const {state} = tab instanceof ConsoleTab ? tab.session : {state: undefined};
        const detached = state?.is === "lost" ? state.detached : tab.leaving && tab.id;
        tab.el.append(new LeftElement([
            ...detached ? [{text: "Reattach", run: () => this.reattach(tab, detached)}] : [],
            {text: "New shell", run: () => this.open(beside(place, {dir}))},
            {text: "Sessions and hosts…", run: () => this.showPalette()},
        ]));
    }

    /**
     * In a tab beside this.
     * @param {Tab} tab
     * @param {string} uri
     * @param {Promise<import("../console/file-tab.js").File>} file
     */
    showFile(tab, uri, file) {
        const win = window.open("", "_blank");
        if (win) showFile(win, uri, file);
        else this.toast.show("Couldn't open a tab to show the file");
    }
}

/**
 * The page's address, and the browser's history of it: an entry for each
 * folder the shell has gone to. Each has its place among them, from which to
 * tell how far the user has gone, to come back if the shell can't go there.
 */
class Address {
    /** @param {(dir: string) => boolean} goTo asks the shell to go to a folder, if it can now */
    constructor(goTo) {
        this.goTo = goTo;
        /** The place of the entry whose folder the shell is in. */
        this.n = Number(history.state?.n ?? 0);
        /** The folder the shell is in; "" till it says. */
        this.dir = "";
        /** @type {string | null} the folder it's to go to, of the entry the browser is at */
        this.asked = null;
        /** The folder the shell was asked to go to and hasn't answered for, or "": it's asked for one at a time. */
        this.sent = "";
        addEventListener("popstate", () => this.went());
    }

    /** The place of the entry the browser is at: one the user typed comes after the last. */
    get here() {
        return Number(history.state?.n ?? this.n + 1);
    }

    /** The user has gone back, forward, or to an address they typed. */
    went() {
        const dir = decode(location.hash);
        if (this.asked === null && this.here === this.n && dir === this.dir) return; // come back, below
        const waiting = this.asked !== null;
        this.asked = dir;
        if (!waiting) this.ask(dir);
    }

    /** @param {string} dir */
    ask(dir) {
        this.sent = dir;
        if (!dir || dir === this.dir) this.at(this.dir);
        else if (!this.goTo(dir)) this.comeBack();
    }

    /** The shell couldn't go there. */
    comeBack() {
        this.asked = null;
        const by = this.n - this.here;
        if (by) history.go(by);
    }

    /**
     * The shell is in a folder, home as ~.
     * @param {string} dir
     */
    at(dir) {
        const was = this.dir;
        this.dir = dir;
        const url = encode(dir);
        if (this.asked !== null && this.asked !== this.sent) this.ask(this.asked); // they've gone on since
        else if (this.asked !== null) {
            // Where it was asked to go; or not, as there's no such folder.
            if (dir === was && this.asked !== dir) return this.comeBack();
            this.asked = null;
            this.n = this.here;
            history.replaceState({n: this.n}, "", url);
        } else if (!was) history.replaceState({n: this.n}, "", url);
        else if (dir !== was) history.pushState({n: ++this.n}, "", url);
    }

    /**
     * Goes back or forward, by the browser.
     * @param {boolean} back
     * @returns {boolean} whether there's a folder to go back to
     */
    move(back) {
        if (back && !this.n) return false;
        history.go(back ? -1 : 1);
        return true;
    }
}

/** A folder, as an address has it: only what would be mistaken there is escaped. @param {string} dir */
function encode(dir) {
    return `#${encodeURI(dir).replace(/[#?&=]/g, encodeURIComponent)}`;
}

/** @param {string} hash */
function decode(hash) {
    try {
        return decodeURIComponent(hash.slice(1));
    } catch {
        return hash.slice(1); // typed, with a % of its own
    }
}
