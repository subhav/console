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
 *     screen: import("./screen.js").Screen | null,
 *     behind: boolean,
 *     selection: {selected: Command | null},
 *     commandEl(c: Command): HTMLElement | null,
 * }} Host
 */
import {lineHeight} from "./appearance.js";
import {paging} from "./session.js";

/** What a line's key scrolls (selection mode's j, k, Up, Down), in lines: a mouse wheel's notch. */
const STEP = 3;

/** How quickly within's glide closes in, in ms: about two thirds of the way in this time. */
const GLIDE = 40;

const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");

/** Keys that scroll, outside what's edited. */
const SCROLL_KEYS = new Set(["PageUp", "PageDown", "Home", "End", "ArrowUp", "ArrowDown", " "]);

/** How long after the user does something that scrolls the view may still be moving for it, in ms. */
const SCROLLING = 500;

/** The least room kept below the prompt, as a fraction of the view's height. */
export const RESERVE = 0.25;

/** How many lines of a command's input are held at the top, scrolled down past: --held, in app.css. */
const HELD = 3;

/**
 * How much taller a command's input is than what's held of it.
 * @param {HTMLElement} input
 * @param {number} [held] how many lines are
 */
export function beyond(input, held = HELD) {
    if (input.matches(".stuck.long")) return parseFloat(input.style.getPropertyValue("--beyond"));
    const {height, lineHeight} = getComputedStyle(input);
    return Math.max(0, parseFloat(height) - held * parseFloat(lineHeight));
}

export class Scroller {
    /** @param {Host} host */
    constructor(host) {
        this.host = host;
        /** The least room kept below the prompt, as a fraction of the view's height. */
        this.reserve = 0.25;
        /** @type {HTMLElement | null} the scrolled list, once rendered */
        this.cells = null;
        /**
         * @type {"end" | Command | null} what the view is kept at as output
         *     arrives, until the user scrolls away: the end, or the top of a
         *     command that's paged or fills the screen
         */
        this.kept = "end";
        /**
         * @type {{above: Command | undefined, gap: number} | null} after
         *     Ctrl-L, where the view's top was put: below the end of a
         *     command, so that folding output above moves it too
         */
        this.cleared = null;
        /** Where the view was last put, to tell the user's scrolling by. */
        this.scrolledTo = -1;
        /** How far it could be scrolled then. */
        this.range = 0;
        /** @type {HTMLElement | null} the room below the prompt */
        this.spacer = null;
        /** @type {HTMLElement | null} the command's input held at the top, scrolled down past */
        this.stuck = null;
        /** Whether the shell's prompt is held at the bottom, scrolled up past. */
        this.promptStuck = false;
        /** When the user last did something that scrolls. */
        this.userAt = -Infinity;
        /** @type {number | null} where within is gliding the view to */
        this.goal = null;
        /** Whether a pointer is pressed, perhaps dragging the scrollbar. */
        this.pressed = false;
        this.gone = new AbortController();
        this.resizeObserver = new ResizeObserver(() => {
            this.unstick(); // it may be of more lines, or fewer
            this.sendSize();
            this.follow();
        });
        /** @type {HTMLElement | null} the current cell: the prompt, or a running command's input */
        this.prompt = null;
        /** @type {HTMLElement[]} what it watches the size of */
        this.sized = [];
        this.sizeObserver = new ResizeObserver(() => this.follow());
        host.addController(this);
    }

    hostUpdated() {
        if (!this.cells) this.start();
        // The list's own children, and found so: a selector would look
        // through all of the output before them.
        const child = (/** @type {string} */ name) => /** @type {HTMLElement | null} */ ([...this.cells?.children ?? []].find((el) => el.classList.contains(name)) ?? null);
        this.spacer = child("spacer");
        // These grow and shrink with no update of ours: the prompt with a line,
        // or a suggestion, and the commands as their output comes into view, as
        // till then how tall it is is a guess. The view follows.
        const sized = [child("current"), child("commands")];
        for (const el of this.sized) if (!sized.includes(el)) this.sizeObserver.unobserve(el);
        for (const el of sized) if (el && !this.sized.includes(el)) this.sizeObserver.observe(el);
        this.sized = sized.filter((el) => el !== null);
        this.prompt = sized[0];
        this.follow();
    }

    /** The list is there, for the first time: watches it scroll, and its size. */
    start() {
        this.cells = /** @type {HTMLElement} */ (this.host.querySelector(".cells"));
        this.cells.addEventListener("scroll", () => this.scrolled());
        for (const type of ["wheel", "touchmove"]) {
            this.cells.addEventListener(type, () => {
                this.userAt = performance.now();
                this.goal = null;
            }, {capture: true, passive: true});
        }
        addEventListener("keydown", (e) => {
            const editing = e.target instanceof Element && e.target.closest("input, textarea, [contenteditable=true]");
            if (SCROLL_KEYS.has(e.key) && !editing && !this.host.behind) this.userAt = performance.now();
        }, {capture: true, passive: true, signal: this.gone.signal});
        // Pressed, perhaps to drag the scrollbar or select text, the view
        // stays under the pointer.
        this.cells.addEventListener("pointerdown", (e) => {
            this.pressed = true;
            this.goal = null;
            if (e.target === this.cells) this.holdHeight(true); // its scrollbar, if anything
        });
        const released = () => {
            if (!this.pressed) return;
            this.noticeScroll(); // it may have been: a click by itself isn't a scroll
            this.pressed = false;
            this.holdHeight(false);
            this.place();
        };
        for (const type of ["pointerup", "pointercancel"]) addEventListener(type, released, {signal: this.gone.signal});
        this.resizeObserver.observe(this.cells);
        const text = this.host.querySelector(".measure"); // whose size may change too
        if (text) this.resizeObserver.observe(text);
    }

    /**
     * Holds the commands as tall as they are, whatever loads or comes, as the
     * scrollbar is dragged: Chromium loses some of the drag each time its height
     * changes, and the thumb falls behind the pointer.
     * @param {boolean} on
     */
    holdHeight(on) {
        const commands = /** @type {HTMLElement | null | undefined} */ (this.cells?.querySelector(":scope > .commands"));
        if (!commands) return;
        commands.style.height = on ? `${commands.getBoundingClientRect().height}px` : "";
        this.cells?.classList.toggle("held", on);
    }

    dispose() {
        this.gone.abort();
        this.resizeObserver.disconnect();
        this.sizeObserver.disconnect();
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

    /**
     * Holds a command at the top of the view, till the user scrolls.
     * @param {Command} c
     */
    hold(c) {
        this.keep(c);
        this.place();
    }

    /** Back to the end, the prompt in its usual place, wherever Ctrl-L put it before. */
    toPrompt() {
        this.cleared = null;
        this.toEnd();
    }

    /** Whether the view is scrolled to the end. (Its scrollHeight and clientHeight are each rounded, and can be a pixel out.) */
    atEnd() {
        const {cells, spacer} = this;
        return !cells || !spacer || spacer.getBoundingClientRect().bottom - cells.getBoundingClientRect().bottom < 1;
    }

    /** Keeps the view where it's kept, as what's in it changes; unless the user has scrolled. */
    follow() {
        this.noticeScroll();
        this.place();
    }

    /**
     * Puts the view where it's kept: at the end of the output,
     * terminal-style, or a command's top. Some room is kept below the
     * prompt's top, at least reserve of the view, which the prompt fills as
     * it grows (a line, a suggestion) before it's pushed up. After Ctrl-L the
     * room is the rest of the view below where it put the prompt, so the
     * view stays put while output fills it, and follows once it's full. None
     * below a program's full screen, which fills the view.
     */
    place() {
        const {cells, spacer} = this;
        if (!cells || !spacer) return;
        const promptHeight = this.prompt?.offsetHeight ?? 0;
        const promptTop = spacer.offsetTop - promptHeight;
        let room = this.host.screen ? 0 : Math.round(cells.clientHeight * this.reserve);
        if (this.cleared && !this.host.screen) {
            const clearedAt = this.end(this.cleared.above) + this.cleared.gap;
            const rest = clearedAt + cells.clientHeight - promptTop;
            if (rest > room) room = rest;
            else this.cleared = null; // filled: back to following
        }
        spacer.style.height = `${Math.max(0, room - promptHeight)}px`;
        if (this.kept && !this.pressed) {
            const top = this.kept === "end" ? cells.scrollHeight : this.host.commandEl(this.kept)?.offsetTop;
            if (top !== undefined) this.scrollTo(top); // or as far as there is
        }
        this.markStuck();
        this.mark();
    }

    /**
     * Changes how it's all laid out, such as the size of text, without moving
     * what the user is reading, or what the view is kept at. (Not every browser
     * sees to that itself.)
     * @param {() => void} change
     * @param {number} [y] where in the window to look for what's to stay put:
     *     the middle of the view, unless given
     */
    steady(change, y) {
        const {cells} = this;
        if (!cells || this.kept || cells.classList.contains("held")) return change();
        const box = cells.getBoundingClientRect();
        y ??= box.top + box.height / 2;
        const el = document.elementFromPoint(box.left + box.width / 2, y);
        if (!el || el === cells || !cells.contains(el)) return change();
        const was = el.getBoundingClientRect();
        this.unstick(); // it's as tall as it was only till then
        change();
        const is = el.getBoundingClientRect();
        const by = is.top + is.height * (y - was.top) / was.height - y;
        if (by) cells.scrollTop += by;
        if (this.goal !== null) this.goal += by;
        this.markStuck();
        this.mark();
    }

    /**
     * Draws the view larger or smaller, without laying it out again, while the
     * user pinches. What will stay put once it's laid out does so meanwhile:
     * what the view is kept at, or else what's at y.
     * @param {number} by 1 for as it's laid out
     * @param {number} y in the window
     */
    magnify(by, y) {
        const {cells, host} = this;
        if (!cells) return;
        if (!host.classList.contains("magnified")) {
            const at = this.kept === "end" ? "100%" : this.kept ? "0" : `${y - cells.getBoundingClientRect().top}px`;
            cells.style.transformOrigin = `0 ${at}`;
        }
        host.classList.toggle("magnified", by !== 1);
        cells.style.transform = by === 1 ? "" : `scale(${by})`;
    }

    /** @param {number} top */
    scrollTo(top) {
        if (!this.cells) return;
        this.goal = null;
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
     * Ctrl-L: like clear in a terminal, but nothing is lost: scrolls so the
     * prompt, or the running command, is at the top of the view.
     * @param {Command | undefined} [c] a command that's to be there instead
     * @param {boolean} [after] or what follows that
     */
    clear(c = this.host.session.running ?? undefined, after = false) {
        const {commands} = this.host.session;
        const first = c ? commands.indexOf(c) + (after ? 1 : 0) : commands.length;
        const top = first < commands.length ? this.host.commandEl(commands[first])?.offsetTop : this.promptTop();
        if (top === undefined) return;
        const above = commands[first - 1];
        this.cleared = {above, gap: top - this.end(above)};
        this.toEnd();
    }

    /**
     * Where the prompt's top is in the list: above the spacer, as it's
     * sticky, held at the bottom of the view when scrolled up past.
     */
    promptTop() {
        const {spacer} = this;
        return spacer ? spacer.offsetTop - (this.prompt?.offsetHeight ?? 0) : undefined;
    }

    /**
     * Where a command ends, or the top, for none.
     * @param {Command | undefined} c
     */
    end(c) {
        const el = c && this.host.commandEl(c);
        return el ? el.offsetTop + el.offsetHeight : 0;
    }

    /**
     * Scrolls the view within a command's output: by a line or a page, or to
     * its top or bottom. Paged output reads on as the view nears its end.
     * @param {HTMLElement} el the command
     * @param {"line+" | "line-" | "page+" | "page-" | "top" | "bottom"} how
     */
    within(el, how) {
        const cells = this.cells;
        if (!cells) return;
        // What covers the view: the command's input, stuck at the top, and
        // the shell's prompt, stuck at the bottom.
        const input = /** @type {HTMLElement | null} */ (el.querySelector(":scope > .cell.input"));
        const view = this.viewHeight();
        const min = el.offsetTop;
        const max = Math.max(min, el.offsetTop + el.offsetHeight - view);
        // A page keeps a line of the last in view.
        const line = Math.round(lineHeight());
        const page = Math.max(line, view - (input ? input.offsetHeight - beyond(input) : 0) - line);
        // From where a glide is going, so keys pressed in a row, or held, add up.
        let top = this.goal ?? cells.scrollTop;
        if (how === "line+") top += STEP * line;
        else if (how === "line-") top -= STEP * line;
        else if (how === "page+") top += page;
        else if (how === "page-") top -= page;
        else if (how === "top") top = min;
        else top = max;
        this.release();
        this.glide(Math.min(max, Math.max(min, top)));
    }

    /**
     * Scrolls the view to top, quickly at first, then slowing into place:
     * each frame covers a share of the rest of the way. A new goal while it
     * glides (a key held down) only moves where it's going, so it keeps its
     * speed, as the browser's own scrolling does. (The browser's smooth
     * scrollTo starts again from rest each time.)
     * @param {number} top
     */
    glide(top) {
        const cells = /** @type {HTMLElement} */ (this.cells);
        const gliding = this.goal !== null;
        this.goal = top;
        if (reducedMotion.matches) {
            cells.scrollTop = top;
            return;
        }
        if (gliding) return;
        let last = performance.now();
        /** @param {number} now */
        const frame = (now) => {
            if (this.goal === null) return; // there, or stopped by the user
            const rest = this.goal - cells.scrollTop;
            // Most of the way in about a tenth of a second, at any frame rate.
            const share = 1 - Math.exp(-(now - last) / GLIDE);
            last = now;
            if (Math.abs(rest) < 1) {
                cells.scrollTop = this.goal;
                this.goal = null;
                return;
            }
            const was = cells.scrollTop;
            cells.scrollTop += Math.sign(rest) * Math.max(1, Math.abs(rest) * share);
            if (cells.scrollTop === was) this.goal = null; // as far as it goes
            else requestAnimationFrame(frame);
        };
        requestAnimationFrame(frame);
    }

    /** The view scrolled, by the user or by script. */
    scrolled() {
        this.noticeScroll();
        // Back at the end, it follows again. Paged output isn't followed: it
        // would read on without end. Nor is anything while a command is
        // selected: the user is reading.
        const {session, selection} = this.host;
        if (!this.kept && this.atEnd() && !session.commands.some(paging) && !selection.selected) this.keep("end");
        this.markStuck();
        this.readAhead();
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
     * Paged output is read as the view nears its end: within two screens,
     * three more screens are read.
     */
    readAhead() {
        const session = this.host.session;
        const c = session.commands.find((c) => c.pager?.state === "paused");
        const el = c && this.host.commandEl(c);
        const cells = this.cells;
        if (!c || !el || !cells) return;
        // Measure what has been read, not what the next frame would show.
        c.output.flush();
        const below = el.offsetTop + el.offsetHeight - (cells.scrollTop + cells.clientHeight);
        if (below <= 2 * cells.clientHeight) session.pagerMore(c, 3 * (session.rows || 24));
    }

    /**
     * The command at a height in the list: the last that starts at it or
     * above.
     * @param {number} top
     */
    commandAt(top) {
        const all = /** @type {HTMLCollectionOf<HTMLElement>} */ (this.host.getElementsByClassName("command"));
        let lo = 0, hi = all.length;
        while (lo < hi) {
            const mid = (lo + hi) >> 1;
            if (all[mid].offsetTop <= top) lo = mid + 1;
            else hi = mid;
        }
        return /** @type {HTMLElement | undefined} */ (all[lo - 1]);
    }

    /**
     * Marks the input of the command scrolled partly out of view as stuck. One
     * of many lines scrolls too, till only as many as are held are in view, and
     * then its first lines are in their place (app.css). It stays as tall as it
     * was, so nothing moves.
     */
    markStuck() {
        const cells = this.cells;
        if (!cells) return;
        const top = cells.scrollTop;
        // Its top is past the view's, by more than a pixel (zoomed,
        // scrollTop is snapped to device pixels, a fraction off the whole
        // pixels of offsetTop), and the input is still all in view, not
        // going with the end of the command.
        const command = this.commandAt(top);
        const input = command?.querySelector(":scope > .cell.input");
        let stuck = null;
        if (command && input instanceof HTMLElement) {
            const by = beyond(input);
            input.style.setProperty("--beyond", `${by}px`);
            input.classList.toggle("long", by > 0);
            if (command.offsetTop + by < top - 1 && command.offsetTop + command.offsetHeight >= top + input.offsetHeight - by) stuck = input;
        }
        if (stuck !== this.stuck) {
            this.unstick();
            stuck?.classList.add("stuck");
            this.stuck = stuck;
        }
        // The prompt is sticky, so where it would be is where the spacer
        // after it starts.
        const {spacer} = this;
        const promptStuck = spacer !== null && spacer.offsetTop > top + cells.clientHeight + 1;
        if (promptStuck !== this.promptStuck) {
            this.promptStuck = promptStuck;
            this.host.requestUpdate();
        }
    }

    /** Has the input that's stuck be all there again, until it's marked again. */
    unstick() {
        this.stuck?.classList.remove("stuck");
        this.stuck = null;
    }

    /**
     * Measures something in a command's input as if it weren't held at the top,
     * where not all of a long one is.
     * @template T
     * @param {() => T} measure
     */
    unheld(measure) {
        const {stuck} = this;
        if (!stuck || !beyond(stuck)) return measure();
        stuck.classList.remove("stuck");
        stuck.style.position = "static";
        try {
            return measure();
        } finally {
            stuck.style.position = "";
            stuck.classList.add("stuck");
        }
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
        let rows = Math.max(5, Math.floor(cells.clientHeight / parseFloat(height)));
        // A program's full screen fills the view below its command's input. It
        // keeps the size it has till it's drawn, and can be measured: a guess
        // too small would lose what's at its top.
        const running = this.host.session.running;
        const screen = running?.output.screen;
        const input = running && this.host.commandEl(running)?.querySelector(":scope > .cell.input");
        if (screen?.term && input instanceof HTMLElement) {
            rows = screen.rowsFor(cells.clientHeight - (input.offsetHeight - beyond(input)) - 1);
        }
        this.host.session.resize(cols, rows);
    }
}
