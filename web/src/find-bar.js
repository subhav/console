/**
 * The find bar (Ctrl-F): finds text in the output, keeps its matches up to
 * date as output arrives, and past the last match, searches on through
 * paged output that hasn't been read yet, as less's "/" would. Opened on a
 * selected command, it finds only in that command, until widened.
 *
 * @typedef {import("./console.js").ConsoleElement} Host
 * @typedef {import("./console.js").Command} Command
 * @typedef {import("./find.js").Match} Match
 */
import {html, nothing} from "lit";
import {findIn, MAX_MATCHES} from "./find.js";
import {dispatch} from "./keys.js";
import {bindings} from "./keymap.js";
import {paging} from "./session.js";

/** What find skips: the prompt, controls, and notes that aren't output. */
const SKIP = ".cell.current, .cell.info, .markers, .gutter, .measure, .expand, .omitted, [hidden]";

/**
 * Where a match is on screen. Inside a block content-visibility skips, the
 * block's place stands in.
 * @param {Match} m
 */
function matchRect(m) {
    try {
        const range = document.createRange();
        range.setStart(m.range.startContainer, m.range.startOffset);
        range.setEnd(m.range.endContainer, m.range.endOffset);
        const r = range.getBoundingClientRect();
        if (r.height) return r;
    } catch {
        // The output changed under it.
    }
    // In collapsed output, the chip stands for it.
    const el = m.range.startContainer.parentElement;
    return (el?.closest(".cell.collapsed") ?? el?.closest(".block") ?? el ?? document.body).getBoundingClientRect();
}

export class Finder {
    /** @param {Host} host */
    constructor(host) {
        this.host = host;
        this.open = false;
        this.query = "";
        /** @type {Command | null} the only command to find in, if any */
        this.scope = null;
        /**
         * @type {Command | null} the command selected when the bar opened,
         * selected again as it closes: the find box took the focus, and so
         * the selection, from it
         */
        this.from = null;
        /** @type {Match[]} */
        this.matches = [];
        this.current = -1;
        /** Counts changes to the output, so matches know when they're stale. */
        this.outputVersion = 0;
        /** outputVersion when matches were found */
        this.version = -1;
        /** How many commands there were at the last update. */
        this.commandCount = 0;
        /** @type {Command | null} the command whose pager is searching on */
        this.waiting = null;
        /** @type {Command | null} the command whose pager last found nothing */
        this.notFound = null;
        this.wrapped = false;
        /** Until matches are found again. */
        this.timer = 0;
        host.addController(this);
    }

    hostUpdated() {
        // A command added is new text to find in. (Output counts itself.)
        const n = this.host.session.commands.length;
        if (n !== this.commandCount) {
            this.commandCount = n;
            this.outputChanged();
        }
    }

    /** The output changed: while open, matches are found again soon. */
    outputChanged() {
        this.outputVersion++;
        if (this.open && !this.timer) {
            this.later(200, () => {
                if (this.open && this.version !== this.outputVersion && this.waiting === null) this.refresh(false);
            });
        }
    }

    /**
     * @param {number} ms
     * @param {() => void} f
     */
    later(ms, f) {
        this.cancel();
        this.timer = setTimeout(() => {
            this.timer = 0;
            f();
        }, ms);
    }

    cancel() {
        clearTimeout(this.timer);
        this.timer = 0;
    }

    /**
     * Opens the find bar, with the selected text if there's a short one. On
     * a selected command, it finds in that command only.
     */
    show() {
        const selected = this.host.selection.selected;
        if (selected || !this.open) this.scope = this.from = selected;
        const text = window.getSelection()?.toString() ?? "";
        if (text && !text.includes("\n") && text.length < 200) {
            this.query = text;
            this.version = -1;
        }
        this.open = true;
        this.host.requestUpdate();
        this.host.updateComplete.then(() => {
            const input = /** @type {HTMLInputElement | null} */ (this.host.querySelector(".find input"));
            input?.focus();
            input?.select();
            if (this.version !== this.outputVersion) this.refresh(true);
        });
    }

    close() {
        this.open = false;
        this.scope = null;
        this.matches = [];
        this.current = -1;
        this.version = -1;
        this.cancel();
        this.highlight();
        this.host.requestUpdate();
        const from = this.from;
        this.from = null;
        // Where it was opened: on the command it was opened on, if it's
        // still there, without moving the view off the last match.
        if (from && this.host.session.commandList.includes(from)) this.host.selection.select(from, "none");
        else this.host.focusInput();
    }

    /** Finds in all the output, not just the scope's command. */
    widen() {
        this.scope = null;
        this.notFound = null;
        this.refresh(true);
        /** @type {HTMLInputElement | null} */ (this.host.querySelector(".find input"))?.focus();
    }

    /** Where to find: the scope's command, or all of it. */
    get root() {
        return this.scope ? this.host.commandEl(this.scope) : this.host.scroller.cells;
    }

    /**
     * F3 and Shift-F3 from anywhere: the next or previous match, or with
     * nothing to find, the find bar.
     * @param {number} by 1 or -1
     */
    again(by) {
        if (!this.open || !this.query) this.show();
        else this.step(by);
    }

    /**
     * Finds the query again. With jump, the current match becomes the first
     * one from the top of the view down, and is scrolled to; otherwise it
     * stays the same match as before, as output changes around it.
     * @param {boolean} jump
     */
    refresh(jump) {
        const cells = this.host.scroller.cells;
        const root = this.root;
        if (!cells || !root) return;
        const before = this.matches[this.current]?.offset ?? -1;
        this.matches = this.query ? findIn(root, this.query, SKIP) : [];
        this.version = this.outputVersion;
        this.wrapped = false;
        if (jump) {
            const top = cells.getBoundingClientRect().top;
            const i = this.matches.findIndex((m) => matchRect(m).bottom > top);
            this.goTo(i >= 0 ? i : this.matches.length - 1);
        } else {
            const i = this.matches.findIndex((m) => m.offset >= before);
            this.current = before < 0 ? -1 : i >= 0 ? i : this.matches.length - 1;
            this.highlight();
            this.host.requestUpdate();
        }
    }

    /**
     * The next or previous match. Past the last, a command's paged output
     * that hasn't all been read is searched on by the server; otherwise
     * find wraps around.
     * @param {number} by 1 or -1
     */
    step(by) {
        this.cancel();
        if (!this.query || this.waiting !== null) return;
        if (this.version !== this.outputVersion) this.refresh(false);
        const n = this.matches.length;
        this.wrapped = false;
        if (by > 0 && this.current >= n - 1) {
            const c = this.scope ? (paging(this.scope) ? this.scope : null) : this.host.session.commands.findLast(paging);
            if (c && this.notFound !== c) {
                this.waiting = c;
                this.host.session.pagerSearch(c, this.query);
                return;
            }
            this.wrapped = n > 0;
            this.goTo(n ? 0 : -1);
        } else if (by < 0 && this.current <= 0) {
            this.wrapped = n > 0;
            this.goTo(n - 1);
        } else {
            this.goTo(this.current + by);
        }
    }

    /**
     * The server's answer to a search of c's paged output.
     * @param {Command} c
     * @param {boolean} found
     */
    answered(c, found) {
        if (this.waiting !== c) return;
        this.waiting = null;
        if (!found) {
            this.notFound = c;
            this.host.requestUpdate();
            return;
        }
        // What it read on the way is in; the match is the first after the
        // last one known.
        c.output.flush();
        const last = this.matches.at(-1)?.offset ?? -1;
        this.refresh(false);
        const i = this.matches.findIndex((m) => m.offset > last);
        this.goTo(i >= 0 ? i : this.matches.length - 1);
    }

    /** @param {number} i */
    goTo(i) {
        this.current = i;
        this.highlight();
        this.host.requestUpdate();
        const m = this.matches[i];
        const cells = this.host.scroller.cells;
        if (!m || !cells) return;
        // A block skipped by content-visibility has no layout inside until
        // it's on screen: bring it there, then place the match itself.
        const el = m.range.startContainer.parentElement;
        // Collapsed output still has its matches: landing on one unfolds it.
        el?.closest(".cell.collapsed")?.querySelector(":scope > .expand")?.dispatchEvent(new MouseEvent("click"));
        (el?.closest(".block") ?? el)?.scrollIntoView({block: "center"});
        requestAnimationFrame(() => {
            const r = matchRect(m);
            if (r.height) cells.scrollTop += r.top - cells.getBoundingClientRect().top - cells.clientHeight / 3;
        });
    }

    /** Highlights the matches, if the browser can (the CSS Custom Highlight API). */
    highlight() {
        if (!("highlights" in CSS)) return;
        CSS.highlights.delete("find");
        CSS.highlights.delete("find-current");
        if (!this.open || !this.matches.length) return;
        CSS.highlights.set("find", new Highlight(...this.matches.map((m) => m.range)));
        const current = this.matches[this.current];
        if (current) CSS.highlights.set("find-current", new Highlight(current.range));
    }

    /** @param {Event} e */
    input = (e) => {
        this.query = /** @type {HTMLInputElement} */ (e.target).value;
        this.notFound = null;
        this.later(120, () => this.refresh(true));
    };

    /** @param {KeyboardEvent} e */
    key = (e) => {
        dispatch(e, bindings("find", {
            next: () => this.step(1),
            previous: () => this.step(-1),
            // In an empty box, Backspace takes the scope away, as a chip would.
            widen: () => (this.scope && !this.query ? this.widen() : false),
            close: () => this.close(),
        }));
    };

    render() {
        if (!this.open) return nothing;
        const n = this.matches.length;
        const paged = this.scope ? paging(this.scope) : this.host.session.commands.some(paging);
        let status = "";
        if (this.waiting !== null) status = "Searching…";
        else if (this.query && n === 0 && !this.notFound) status = paged ? "None read yet; Enter searches on" : "No matches";
        else if (n) status = `${this.current + 1} of ${n.toLocaleString()}${n >= MAX_MATCHES ? "+" : ""}`;
        let note = "";
        if (this.notFound) {
            note = paging(this.notFound) ? "Not in the next 200,000 lines; Enter searches on" : "No more matches";
        } else if (this.wrapped) {
            note = "Wrapped";
        }
        return html`
            <div class="find" role="search">
                ${this.scope ? html`<span class="find-scope" title=${`Finding in ${this.scope.input}`}>in: <span class="find-scope-name">${this.scope.input}</span><button class="icon"
                    title="Find in all output (Backspace)" aria-label="Find in all output" @click=${() => this.widen()}>✕</button></span>` : nothing}
                <input type="text" placeholder="Find in output" aria-label="Find in output" spellcheck="false"
                    .value=${this.query} @input=${this.input} @keydown=${this.key}>
                <span class="find-status" aria-live="polite">${status}${status && note ? " · " : ""}${note}</span>
                <button class="icon" title="Previous match (Shift+Enter)" aria-label="Previous match" @click=${() => this.step(-1)}>↑</button>
                <button class="icon" title="Next match (Enter)" aria-label="Next match" @click=${() => this.step(1)}>↓</button>
                <button class="icon" title="Close (Escape)" aria-label="Close find" @click=${() => this.close()}>✕</button>
            </div>`;
    }
}
