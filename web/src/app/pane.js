/**
 * A pane of a page: tabs, one of which is shown. A page is one of them; or, if
 * it's split (an experiment), two side by side. What's in it is said only here:
 * a tab doesn't know which it's in (Page.paneOf).
 */

/** @typedef {import("./page.js").Tab} Tab */

export class Pane {
    /** @type {Tab[]} */
    tabs = [];
    /** @type {Tab | undefined} the one that's shown: there's always one, once it has any */
    front = undefined;

    /** @param {Tab} tab @param {number} [at] if not said, after the rest */
    insert(tab, at = Infinity) {
        this.tabs.splice(at, 0, tab);
    }

    /** @param {Tab} tab one of them @returns {Tab | undefined} the one by it, which would be next */
    take(tab) {
        const at = this.tabs.indexOf(tab);
        this.tabs.splice(at, 1);
        return this.tabs[Math.min(at, this.tabs.length - 1)];
    }
}
