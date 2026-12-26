/**
 * Where the view is scrolled: following the end of the output as it
 * arrives, terminal-style, holding a paged command at the top, reading on
 * through paged output, and telling the server the view's size.
 *
 * @typedef {import("./session.js").Command<import("./output.js").OutputView>} Command
 *
 * What it scrolls, the console, as far as it needs to know:
 * @typedef {import("lit").LitElement & {
 *     session: import("./session.js").Session<import("./output.js").OutputView>,
 *     behind: boolean,
 *     selection: {selected: Command | null},
 *     commandEl(c: Command): HTMLElement | null,
 * }} Host
 */

/** Keys that scroll, outside what's edited. */
const SCROLL_KEYS = new Set(["PageUp", "PageDown", "Home", "End", "ArrowUp", "ArrowDown", " "]);

/** How long after the user does something that scrolls the view may still be moving for it, in ms. */
const SCROLLING = 500;

/** The least room kept below the prompt, as a fraction of the view's height. */
const RESERVE = 0.25;

export class Scroller {
    /** @param {Host} host */
    constructor(host) {
        this.host = host;
        /** @type {HTMLElement | null} the scrolled list, once rendered */
        this.cells = null;
        /**
         * @type {"end" | Command | null} what the view is kept at as output
         *     arrives, until the user scrolls away: the end, or the top of a
         *     command that's paged or fills the screen
         */
        this.kept = "end";
        /** Where the view was last put, to tell the user's scrolling by. */
        this.scrolledTo = -1;
        /** How far it could be scrolled then. */
        this.range = 0;
        /** @type {HTMLElement | null} the room below the prompt */
        this.spacer = null;
        /** When the user last did something that scrolls. */
        this.userAt = -Infinity;
        /** Whether a pointer is pressed, perhaps dragging the scrollbar. */
        this.pressed = false;
        this.gone = new AbortController();
        this.resizeObserver = new ResizeObserver(() => {
            this.sendSize();
            this.follow();
        });
        /** @type {HTMLElement | null} the current cell: the prompt, or a running command's input */
        this.prompt = null;
        this.promptObserver = new ResizeObserver(() => this.follow());
        host.addController(this);
    }

    hostUpdated() {
        if (!this.cells) this.start();
        // The list's own children, and found so: a selector would look
        // through all of the output before them.
        const child = (/** @type {string} */ name) => /** @type {HTMLElement | null} */ ([...this.cells?.children ?? []].find((el) => el.classList.contains(name)) ?? null);
        this.spacer = child("spacer");
        const prompt = child("current");
        // The prompt grows and shrinks with no update of ours: a line, a
        // suggestion. The room below it follows.
        if (prompt !== this.prompt) {
            if (this.prompt) this.promptObserver.unobserve(this.prompt);
            if (prompt) this.promptObserver.observe(prompt);
            this.prompt = prompt;
        }
        this.follow();
    }

    /** The list is there, for the first time: watches it scroll, and its size. */
    start() {
        this.cells = /** @type {HTMLElement} */ (this.host.querySelector(".cells"));
        this.cells.addEventListener("scroll", () => this.scrolled());
        for (const type of ["wheel", "touchmove"]) {
            this.cells.addEventListener(type, () => {
                this.userAt = performance.now();
            }, {capture: true, passive: true});
        }
        addEventListener("keydown", (e) => {
            const editing = e.target instanceof Element && e.target.closest("input, textarea, [contenteditable=true]");
            if (SCROLL_KEYS.has(e.key) && !editing && !this.host.behind) this.userAt = performance.now();
        }, {capture: true, passive: true, signal: this.gone.signal});
        // Pressed, perhaps to drag the scrollbar or select text, the view
        // stays under the pointer.
        this.cells.addEventListener("pointerdown", () => {
            this.pressed = true;
        });
        const released = () => {
            if (!this.pressed) return;
            this.noticeScroll(); // it may have been: a click by itself isn't a scroll
            this.pressed = false;
            this.place();
        };
        for (const type of ["pointerup", "pointercancel"]) addEventListener(type, released, {signal: this.gone.signal});
        this.resizeObserver.observe(this.cells);
        const text = this.host.querySelector(".measure"); // whose size may change too
        if (text) this.resizeObserver.observe(text);
    }

    dispose() {
        this.gone.abort();
        this.resizeObserver.disconnect();
        this.promptObserver.disconnect();
    }

    /**
     * What the view is kept at from now on, wherever it's been scrolled.
     * @param {"end" | Command | null} what
     */
    keep(what) {
        this.kept = what;
        this.mark();
    }

    /** Notes where the view is put, for noticeScroll. */
    mark() {
        if (!this.cells) return;
        this.scrolledTo = this.cells.scrollTop;
        this.range = this.cells.scrollHeight - this.cells.clientHeight;
    }

    /** Whether the view follows the end of the output. */
    get following() {
        return this.kept === "end";
    }

    /** Leaves the view where it is: the user is reading. */
    release() {
        this.keep(null);
    }

    /** Back to following the end of the output. */
    toEnd() {
        this.keep("end");
        this.place();
    }

    /** Whether the view is scrolled to the end. */
    atEnd() {
        const cells = this.cells;
        return !cells || cells.scrollHeight - cells.scrollTop - cells.clientHeight < 1;
    }

    /** Keeps the view where it's kept, as what's in it changes; unless the user has scrolled. */
    follow() {
        this.noticeScroll();
        this.place();
    }

    /**
     * Puts the view where it's kept: at the end of the output,
     * terminal-style, or a command's top. Some room is kept below the
     * prompt's top, at least RESERVE of the view, which the prompt fills as
     * it grows (a line, a suggestion) before it's pushed up. After Ctrl-L the
     * room is the rest of the view below where it put the prompt, so the
     * view stays put while output fills it, and follows once it's full. None
     * below a program's full screen, which fills the view.
     */
    place() {
        const {cells, spacer} = this;
        if (!cells || !spacer) return;
        const promptHeight = this.prompt?.offsetHeight ?? 0;
        let room = Math.round(cells.clientHeight * RESERVE);
        spacer.style.height = `${Math.max(0, room - promptHeight)}px`;
        if (this.kept && !this.pressed) {
            const top = this.kept === "end" ? cells.scrollHeight : this.host.commandEl(this.kept)?.offsetTop;
            if (top !== undefined) this.scrollTo(top); // or as far as there is
        }
        this.mark();
    }

    /** @param {number} top */
    scrollTo(top) {
        if (!this.cells) return;
        this.cells.scrollTop = top;
    }

    /**
     * Scrolls to a command: its top to the top of the view, or to reveal it,
     * as little as shows all of it (or as much as fits, from its top), and
     * not at all if it's in view.
     * @param {HTMLElement} el
     * @param {"top" | "reveal"} how
     */
    toCommand(el, how) {
        const cells = this.cells;
        if (!cells) return;
        const top = el.offsetTop;
        const bottom = top + el.offsetHeight;
        const view = this.viewHeight();
        if (how === "top" || top < cells.scrollTop) this.scrollTo(top);
        else if (bottom > cells.scrollTop + view) this.scrollTo(Math.min(top, bottom - view));
    }

    /** The height of the view the shell's prompt, held at the bottom, leaves. */
    viewHeight() {
        const held = this.prompt?.matches(".idle, .paused") ? this.prompt.offsetHeight : 0;
        return (this.cells?.clientHeight ?? 0) - held;
    }

    /**
     * Where the prompt's top is in the list: above the spacer, as it's
     * sticky, held at the bottom of the view when scrolled up past.
     */
    promptTop() {
        const {spacer} = this;
        return spacer ? spacer.offsetTop - (this.prompt?.offsetHeight ?? 0) : undefined;
    }

    /** The view scrolled, by the user or by script. */
    scrolled() {
        this.noticeScroll();
        // Back at the end, it follows again, unless a command is selected:
        // the user is reading.
        if (!this.kept && this.atEnd() && !this.host.selection.selected) this.keep("end");
    }

    /**
     * Lets go of the view if the user has scrolled it, that is, if it's not
     * where it was put. The scroll event comes later than the scroll, so this
     * is also called before the view is put anywhere again.
     *
     * The browser moves the view too, but only as what's in it changes size:
     * if that has changed, the user must also just have done something that
     * scrolls. And two moves are never the user's: down, when the view follows
     * the end, and up to the end, as what's in it got shorter.
     */
    noticeScroll() {
        const {cells, kept} = this;
        if (!cells || !kept) return;
        const same = cells.scrollHeight - cells.clientHeight === this.range;
        const user = this.pressed || performance.now() - this.userAt < SCROLLING;
        if (!same && !user) return this.mark();
        const by = cells.scrollTop - this.scrolledTo;
        if (Math.abs(by) < 0.5 || (by < 0 ? this.atEnd() : this.following)) return;
        this.release();
        this.host.requestUpdate();
    }

    /**
     * Tells the server how many columns fit, so programs wrap and size bars
     * to fit, and how many rows, for a program's full screen.
     */
    sendSize() {
        const cells = this.cells;
        const probe = this.host.querySelector(".measure");
        if (!cells || !probe) return;
        const {width, height, paddingLeft, paddingRight} = getComputedStyle(probe);
        const room = cells.clientWidth - parseFloat(paddingLeft) - parseFloat(paddingRight);
        // One column to spare: we wrap by width, not by column like a
        // terminal, so a line exactly as wide as the window would wrap on
        // a glyph a little wider than the font's, as a progress bar's
        // ▋ from another font is.
        const cols = Math.max(20, Math.floor(room / parseFloat(width) * 10) - 1);
        const rows = Math.max(5, Math.floor(cells.clientHeight / parseFloat(height)));
        this.host.session.resize(cols, rows);
    }
}
