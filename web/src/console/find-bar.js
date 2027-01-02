/**
 * The find bar (Ctrl-F): finds text in commands and their output, keeps its
 * matches up to date as output arrives, and past the last match, searches
 * on through paged output that hasn't been read yet, as less's "/" would.
 * Opened on a selected command, it finds only in that command, until
 * widened.
 *
 * The server finds in output (most of which isn't loaded: see output.js),
 * saying which lines match how many times; a match is the kth in its line.
 * Those in lines that are loaded are highlighted.
 *
 * @typedef {import("./session.js").Command<import("./output.js").OutputView>} Command
 *
 * What it finds in, the console, as far as it needs to know:
 * @typedef {import("lit").LitElement & {
 *     session: import("./session.js").Session<import("./output.js").OutputView>,
 *     scroller: import("./scroller.js").Scroller,
 *     selection: import("./selection.js").Selection,
 *     behind: boolean,
 *     commandEl(c: Command): HTMLElement | null,
 *     focusInput(): void,
 * }} Host
 *
 * @typedef {{command: Command, cell: number, line: number, k: number}} Match
 *     the kth in a line of a cell of a command's output, or with cell -1,
 *     in its input
 */
import {html, nothing} from "lit";
import {findIn, MAX_MATCHES} from "./find.js";
import {bindings, dispatch} from "../ui/keys.js";
import {KEYMAP} from "./keymap.js";
import {paging} from "./session.js";

/**
 * A StaticRange's place on screen.
 * @param {StaticRange} r
 */
export function rangeRect(r) {
    try {
        const range = document.createRange();
        range.setStart(r.startContainer, r.startOffset);
        range.setEnd(r.endContainer, r.endOffset);
        return range.getBoundingClientRect();
    } catch {
        return null; // the output changed under it
    }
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
        /** @type {Match[]} in order */
        this.matches = [];
        this.current = -1;
        /** Counts changes to the output, so matches know when they're stale. */
        this.outputVersion = 0;
        this.version = -1;
        /** How many commands there were at the last update. */
        this.commandCount = 0;
        /** @type {Command | null} the command whose pager is searching on */
        this.waiting = null;
        /** @type {Command | null} the command whose pager last found nothing */
        this.notFound = null;
        this.wrapped = false;
        /** The timer to find matches again. */
        this.timer = 0;
        /** Counts finds, so only the last one's answer counts. */
        this.finds = 0;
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
                if (this.version !== this.outputVersion && this.waiting === null) this.refresh(false);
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
     * Where a command's input is, to find in.
     * @param {Command} c
     */
    inputEl(c) {
        return this.host.commandEl(c)?.querySelector(".cell.input .input-text") ?? null;
    }

    /**
     * Whether a comes before b.
     * @param {Match} a
     * @param {Match} b
     */
    before(a, b) {
        const commands = this.host.session.commands;
        const ca = commands.indexOf(a.command), cb = commands.indexOf(b.command);
        return ca !== cb ? ca < cb : a.cell !== b.cell ? a.cell < b.cell : a.line !== b.line ? a.line < b.line : a.k < b.k;
    }

    /**
     * Finds the query again. With jump, the current match becomes the first
     * one from the top of the view down, and is scrolled to; otherwise it
     * stays the same match as before, as output changes around it.
     * @param {boolean} jump
     */
    async refresh(jump) {
        const version = this.outputVersion;
        const query = this.query;
        const find = ++this.finds;
        const found = query ? await this.host.session.findInOutput(query) : [];
        if (find !== this.finds || !this.open) return;
        const before = this.matches[this.current];
        /** @type {Match[]} */
        const matches = [];
        for (const command of this.scope ? [this.scope] : this.host.session.commands) {
            const input = command.isCommand ? this.inputEl(command) : null;
            const inInput = input ? findIn(input, query).length : 0;
            for (let k = 0; k < inInput; k++) matches.push({command, cell: -1, line: 0, k});
            for (const f of found) {
                // The shell's output, id 0, is in several Commands, between the others.
                if (f.id !== command.id || command.id === 0 && !command.output.cell(f.cell)) continue;
                for (let k = 0; k < f.count; k++) matches.push({command, cell: f.cell, line: f.line, k});
            }
        }
        this.matches = matches.slice(0, MAX_MATCHES);
        this.version = version;
        this.wrapped = false;
        if (jump) {
            const top = this.host.scroller.cells?.getBoundingClientRect().top ?? 0;
            const i = this.matches.findIndex((m) => this.rect(m).bottom > top);
            this.goTo(i >= 0 ? i : this.matches.length - 1);
        } else {
            const i = before ? this.matches.findIndex((m) => !this.before(m, before)) : -1;
            this.current = !before ? -1 : i >= 0 ? i : this.matches.length - 1;
            this.highlight();
            this.host.requestUpdate();
        }
    }

    /**
     * Where the line that a match is in is: see OutputView.locate.
     * @param {Match} m
     */
    locate({command, cell, line}) {
        if (cell >= 0) return command.output.locate(cell, line);
        const el = this.inputEl(command);
        return el && {el, loaded: true};
    }

    /**
     * A match's text, if it's loaded.
     * @param {Match} m
     */
    range(m) {
        const at = this.locate(m);
        return at?.loaded ? findIn(at.el, this.query)[m.k] ?? null : null;
    }

    /**
     * What a match is in, on screen: the folded output's chip, if it's
     * folded, else its line, or what stands in for it.
     * @param {Match} m
     */
    place(m) {
        const el = this.locate(m)?.el;
        return el?.closest(".cell.collapsed") ?? el ?? null;
    }

    /**
     * Where a match is on screen, or what it's in.
     * @param {Match} m
     */
    rect(m) {
        return this.host.scroller.unheld(() => {
            const r = this.range(m);
            const rect = r && rangeRect(r);
            return rect?.height ? rect : (this.place(m) ?? document.body).getBoundingClientRect();
        });
    }

    /**
     * The next or previous match. Past the last, a command's paged output
     * that hasn't all been read is searched on by the server; otherwise
     * find wraps around.
     * @param {number} by 1 or -1
     */
    async step(by) {
        this.cancel();
        if (!this.query || this.waiting !== null) return;
        if (this.version !== this.outputVersion) await this.refresh(false);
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
    async answered(c, found) {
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
        const last = this.matches.at(-1);
        await this.refresh(false);
        const i = last ? this.matches.findIndex((m) => this.before(last, m)) : 0;
        this.goTo(i >= 0 ? i : this.matches.length - 1);
    }

    /**
     * Makes match i the current one, and shows it: unfolded, its lines
     * loaded, a third of the way down the view.
     * @param {number} i
     */
    async goTo(i) {
        this.current = i;
        this.highlight();
        this.host.requestUpdate();
        const m = this.matches[i];
        const cells = this.host.scroller.cells;
        if (!m || !cells) return;
        // The view goes to it, not on with the output.
        this.host.scroller.release();
        // Folded output still has its matches: landing on one unfolds it.
        this.place(m)?.closest(".cell.collapsed")?.querySelector(":scope > .expand")?.dispatchEvent(new MouseEvent("click"));
        this.place(m)?.scrollIntoView({block: "center"});
        // Its lines load, scrolled to.
        let r = this.range(m);
        for (let frames = 0; !r && frames < 60; frames++) {
            await new Promise((resolve) => requestAnimationFrame(resolve));
            r = this.range(m);
        }
        if (this.matches[this.current] !== m) return;
        this.highlight();
        const rect = r && this.host.scroller.unheld(() => rangeRect(r));
        if (rect?.height) cells.scrollTop += rect.top - cells.getBoundingClientRect().top - cells.clientHeight / 3;
    }

    /**
     * Highlights the matches that are loaded, if the browser can (the CSS
     * Custom Highlight API).
     */
    highlight() {
        if (!("highlights" in CSS) || this.host.behind) return; // the page has one set of them
        CSS.highlights.delete("find");
        CSS.highlights.delete("find-current");
        if (!this.open || !this.matches.length) return;
        /** @type {StaticRange[]} */
        const ranges = [];
        // Each line with matches in it, found in once: at its first.
        for (const m of this.matches) {
            if (m.k > 0) continue;
            const at = this.locate(m);
            if (at?.loaded) ranges.push(...findIn(at.el, this.query));
        }
        if (ranges.length) CSS.highlights.set("find", new Highlight(...ranges));
        const current = this.matches[this.current];
        const r = current && this.range(current);
        if (r) CSS.highlights.set("find-current", new Highlight(r));
    }

    /** @param {Event} e */
    input = (e) => {
        this.query = /** @type {HTMLInputElement} */ (e.target).value;
        this.notFound = null;
        this.later(120, () => this.refresh(true));
    };

    /** @param {KeyboardEvent} e */
    key = (e) => {
        dispatch(e, bindings(KEYMAP.find, {
            next: () => void this.step(1),
            previous: () => void this.step(-1),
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
        else if (n) status = ofMatches(this.current, n);
        let note = "";
        if (this.notFound) {
            note = paging(this.notFound) ? "Not in the next 200,000 lines; Enter searches on" : "No more matches";
        } else if (this.wrapped) {
            note = "Wrapped";
        }
        return findBar({
            what: "Find in output", query: this.query, status, note, input: this.input, key: this.key, step: (by) => this.step(by), close: () => this.close(),
            scope: this.scope ? html`<span class="find-scope" title=${`Finding in ${this.scope.input}`}>in: <span class="find-scope-name">${this.scope.input}</span><button class="icon"
                title="Find in all output (Backspace)" aria-label="Find in all output" @click=${() => this.widen()}>✕</button></span>` : nothing,
        });
    }
}

/**
 * The bar itself, over the top right of what's found in.
 * @param {object} bar
 * @param {string} bar.what it does, as the box says
 * @param {string} bar.query
 * @param {string} bar.status how many there are, and which one it's at
 * @param {string} [bar.note]
 * @param {unknown} [bar.scope] the part it finds in
 * @param {(e: Event) => void} bar.input
 * @param {(e: KeyboardEvent) => void} bar.key
 * @param {(by: number) => void} bar.step
 * @param {() => void} bar.close
 */
export function findBar({what, query, status, note = "", scope = nothing, input, key, step, close}) {
    return html`
        <div class="find" role="search">
            ${scope}
            <input type="text" placeholder=${what} aria-label=${what} spellcheck="false" .value=${query} @input=${input} @keydown=${key}>
            <span class="find-status" aria-live="polite">${status}${status && note ? " · " : ""}${note}</span>
            <button class="icon" title="Previous match (Shift+Enter)" aria-label="Previous match" @click=${() => step(-1)}>↑</button>
            <button class="icon" title="Next match (Enter)" aria-label="Next match" @click=${() => step(1)}>↓</button>
            <button class="icon" title="Close (Escape)" aria-label="Close find" @click=${close}>✕</button>
        </div>`;
}

/** Which match it's at, of how many. @param {number} at @param {number} n */
export const ofMatches = (at, n) => `${at + 1} of ${n.toLocaleString()}${n >= MAX_MATCHES ? "+" : ""}`;
