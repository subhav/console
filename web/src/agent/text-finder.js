/**
 * Finding in what's a page to read, such as a conversation: in the text there
 * is on it, as a browser does, with the bar that a console's has (find-bar.js,
 * where a server finds in what isn't on the page). What's folded isn't found.
 */
import {nothing} from "lit";
import {findBar, ofMatches, rangeRect} from "../console/find-bar.js";
import {MAX_MATCHES, findIn} from "../console/find.js";
import {KEYMAP} from "../console/keymap.js";
import {bindings, dispatch} from "../ui/keys.js";

export class TextFinder {
    /**
     * @param {import("lit").LitElement} host what it finds in, which draws the bar
     * @param {object} page
     * @param {() => HTMLElement | null} page.within what scrolls
     * @param {() => Element[]} page.texts what has text, in order; a match is within one
     * @param {() => void} page.left the view goes to a match, and is to stay there
     * @param {() => void} page.done the bar is closed
     */
    constructor(host, page) {
        this.host = host;
        this.page = page;
        this.open = false;
        this.query = "";
        /** @type {StaticRange[]} */
        this.matches = [];
        this.current = -1;
        host.addController(this);
    }

    /** More may have been said. */
    hostUpdated() {
        if (this.open) this.find(false);
    }

    /** @param {string} [text] what to find, if not what's selected */
    show(text = getSelection()?.toString() ?? "") {
        if (text && !text.includes("\n") && text.length < 200) this.query = text;
        this.open = true;
        this.host.requestUpdate();
        this.host.updateComplete.then(() => {
            const input = /** @type {HTMLInputElement | null} */ (this.host.querySelector(".find input"));
            input?.focus();
            input?.select();
            this.find(true);
        });
    }

    close() {
        this.open = false;
        this.matches = [];
        this.current = -1;
        this.highlight();
        this.host.requestUpdate();
        this.page.done();
    }

    /** The next match, or the one before; or what to find, if nothing is. @param {number} by 1 or -1 */
    again(by) {
        if (!this.open || !this.query) this.show();
        else this.step(by);
    }

    /** @param {number} by 1 or -1, around the ends */
    step(by) {
        const n = this.matches.length;
        if (n) this.goTo((this.current + by + n) % n);
    }

    /** Finds it all again. @param {boolean} jump and goes to the first from the top of the view; or stays where it was */
    find(jump) {
        const {length: had} = this.matches, {current: at} = this;
        this.matches = this.page.texts().flatMap((el) => findIn(el, this.query)).slice(0, MAX_MATCHES);
        const n = this.matches.length;
        if (jump) {
            const top = this.page.within()?.getBoundingClientRect().top ?? 0;
            const next = this.matches.findIndex((m) => (rangeRect(m)?.bottom ?? 0) > top);
            return this.goTo(next < 0 ? n - 1 : next);
        }
        this.current = Math.min(at, n - 1);
        this.highlight();
        if (n !== had || this.current !== at) this.host.requestUpdate();
    }

    /** @param {number} i */
    goTo(i) {
        this.current = i;
        this.highlight();
        this.host.requestUpdate();
        const within = this.page.within(), rect = this.matches[i] && rangeRect(this.matches[i]);
        if (!within || !rect) return;
        this.page.left();
        const {top} = within.getBoundingClientRect(), height = within.clientHeight;
        // Under what may stay at the top, or it's brought a third of the way down.
        if (rect.top < top + height / 6 || rect.bottom > top + height) within.scrollTop += rect.top - top - height / 3;
    }

    /** Shows them, if the browser can; the page has one set of them, for what's in front. */
    highlight() {
        if (!("highlights" in CSS) || this.host.closest(".behind, .aside")) return;
        CSS.highlights.delete("find");
        CSS.highlights.delete("find-current");
        if (this.matches.length) CSS.highlights.set("find", new Highlight(...this.matches));
        const at = this.matches[this.current];
        if (at) CSS.highlights.set("find-current", new Highlight(at));
    }

    input = (/** @type {Event} */ e) => {
        this.query = /** @type {HTMLInputElement} */ (e.target).value;
        this.find(true);
    };

    key = (/** @type {KeyboardEvent} */ e) => dispatch(e, bindings(KEYMAP.find, {
        next: () => this.step(1),
        previous: () => this.step(-1),
        widen: () => false,
        close: () => this.close(),
    }));

    render() {
        const {matches: {length: n}, query} = this;
        return this.open ? findBar({
            what: "Find in conversation", query, status: n ? ofMatches(this.current, n) : query ? "No matches" : "",
            input: this.input, key: this.key, step: (by) => this.step(by), close: () => this.close(),
        }) : nothing;
    }
}
