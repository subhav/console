/**
 * A page of consoles, each a Tab: what a browser's tab (browser-tab.js) and
 * the app's window (app-window.js) have in common. It shows one of them, the
 * one in front, with a palette, and notes over it.
 */
import {savePlaces, savedPlaces} from "./app.js";
import {Tab} from "./tab.js";
import {ToastElement} from "./toast.js";

/** @typedef {import("./app.js").Place} Place */

/** @abstract */
export class Page {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        this.win = win;
        /** @type {Tab[]} */
        this.tabs = [];
        /** @type {Tab | undefined} */
        this.front = undefined;
        this.redraw = 0;
        /** The title the window was last told of. */
        this.title = "";
        this.pages = document.createElement("main");
        this.toast = new ToastElement();
    }

    /** Puts up the tabs it had, if the page has reloaded; or the first. */
    start() {
        document.body.append(this.pages, this.toast);
        const {places, front} = savedPlaces();
        for (const place of places) this.add(place);
        this.show(this.tabs[front] ?? this.tabs[0]);
        // A middle click on a tab or a link is for that alone. On Linux, it
        // would then paste the selection too, wherever the focus is by now.
        addEventListener("mouseup", (e) => {
            if (e.button === 1 && /** @type {Element} */ (e.target).closest("[role=tab], a")) e.preventDefault();
        });
    }

    /**
     * Opens a console somewhere else, beside this one.
     * @abstract
     * @param {Place} place
     */
    open(place) {}

    /**
     * A tab's shell has exited, or its session been left.
     * @abstract
     * @param {Tab} tab
     */
    ended(tab) {}

    /**
     * Shows a file a link names, which the server can't open.
     * @abstract
     * @param {Tab} tab
     * @param {string} uri
     * @param {Promise<import("./file-tab.js").File>} file
     */
    showFile(tab, uri, file) {}

    /**
     * Adds a tab, behind the one in front.
     * @param {Place} place
     * @param {number} [at]
     */
    add(place, at = this.tabs.length) {
        const tab = new Tab(place, this);
        this.tabs.splice(at, 0, tab);
        this.pages.append(tab.el);
        tab.conn.connect();
        return tab;
    }

    /**
     * Puts a tab in front.
     * @param {Tab} tab
     */
    show(tab) {
        if (tab === this.front) return;
        const last = this.front;
        this.front = tab;
        tab.setFront(true); // first, so the focus goes from one to the other
        last?.setFront(false);
        this.changed();
    }

    /** @param {Tab} tab not the only one */
    remove(tab) {
        const at = this.tabs.indexOf(tab);
        if (at < 0) return;
        this.tabs.splice(at, 1);
        if (tab === this.front) this.show(this.tabs[Math.min(at, this.tabs.length - 1)]);
        tab.dispose();
        this.changed();
    }

    /** Updates the page, on the next frame: something shown may have changed, in a tab or in which tabs there are. */
    changed() {
        this.redraw ||= requestAnimationFrame(() => {
            this.redraw = 0;
            if (this.front) this.update(this.front);
        });
    }

    /** Shows what's changed. @param {Tab} front */
    update(front) {
        if (front.title && front.title !== this.title) {
            this.title = front.title;
            this.win.setTitle(front.title);
        }
        // For if the page reloads.
        savePlaces(this.tabs.map((t) => t.place), this.tabs.indexOf(front));
    }
}
