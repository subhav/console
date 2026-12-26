/**
 * The page in a browser's tab: one console, with a status bar under it. The
 * browser has the rest: tabs; and an address, which is the folder, after the
 * # (#~/src/console), so that its back and forward go through the folders
 * the shell has been in, and one may be typed there.
 */
import {Page} from "./page.js";
import {StatusElement} from "./status.js";
import {showFile} from "./file-tab.js";

/** @typedef {import("./tab.js").Tab} Tab */

export class BrowserTab extends Page {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        super(win);
        this.status = new StatusElement(this.places, () => this.showPalette());
    }

    start() {
        super.start();
        document.body.append(this.status);
    }

    /** @param {Tab} front */
    update(front) {
        super.update(front);
        this.status.tab = front;
        this.status.requestUpdate();
    }

    /** @param {import("./app.js").Place} place */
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
    }

    /**
     * In a tab beside this.
     * @param {Tab} tab
     * @param {string} uri
     * @param {Promise<import("./file-tab.js").File>} file
     */
    showFile(tab, uri, file) {
        const win = window.open("", "_blank");
        if (win) showFile(win, uri, file);
        else this.toast.show("Couldn't open a tab to show the file");
    }
}
