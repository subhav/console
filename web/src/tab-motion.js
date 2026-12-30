/**
 * How tabs come and go: as in libadwaita (adw-tab-box.c), one that's opened
 * grows from nothing, one that's closed shrinks to it, and the others make
 * way. As one's closed by the pointer, the rest stay as wide as they were
 * till that leaves them, so that the next one's button is where that one's
 * was. What's dragged moves by itself (tab-strip.js).
 */

/**
 * @template {import("./tab-strip.js").TabLike} T
 * @typedef {import("./tab-strip.js").TabStripElement<T>} Strip
 */

const steady = matchMedia("(prefers-reduced-motion: reduce)");
const DURATION = 200;

/** @template {import("./tab-strip.js").TabLike} T */
export class TabMotion {
    /** @param {Strip<T>} strip */
    constructor(strip) {
        this.strip = strip;
        /** @type {T[]} those drawn, in order: the strip's, and those going */
        this.rows = [];
        /** @type {T[]} the strip's as last drawn */
        this.tabs = [];
        /** @type {T[]} */
        this.going = [];
        /** @type {Map<T, number> | null} how wide each stays, for now */
        this.frozen = null;
        /** @type {Map<T, number> | null} how wide each was, if they're to go from there */
        this.from = null;
        this.thawed = false; // they were frozen till now
        this.dragged = false; // one was, as last drawn
        /** @type {number | null} the bar's, as one comes or goes */
        this.height = null;
        /** @type {Map<T, number>} how wide each was last to be */
        this.to = new Map();
        /** @type {Animation[]} */
        this.running = [];
    }

    /** Before they're drawn: what has come or gone. */
    before() {
        const {strip, tabs} = this;
        const now = strip.tabs;
        const gone = tabs.filter((t) => !now.includes(t));
        const come = now.some((t) => !tabs.includes(t));
        const changed = come || gone.length > 0 || this.thawed;
        // All at once: the window's first, and one that was dragged here, or away, or comes from the sidebar.
        const still = !tabs.length || steady.matches || this.dragged || Boolean(strip.drag) || Boolean(strip.moved);
        this.tabs = [...now];
        this.dragged = Boolean(strip.drag);
        this.thawed = false;
        this.height = changed && tabs.length && !steady.matches ? strip.bar?.offsetHeight ?? null : null;
        this.from = null;
        if (come) this.frozen = null;
        if (still) {
            if (changed || strip.drag) this.going = [];
        } else if (changed) {
            this.from = this.widths();
            const last = gone.includes(/** @type {T} */ (tabs.at(-1))); // the others then grow up to the pointer
            if (gone.length && !last && now.length > 1 && strip.matches(":hover")) this.frozen ??= this.running.length ? this.to : this.from;
            this.going = [...this.going, ...gone].filter((t) => !now.includes(t));
        }
        // Each that's going stays after what it was after.
        const was = this.rows;
        this.rows = [...strip.all];
        for (const t of was) if (this.going.includes(t)) this.rows.splice(this.rows.indexOf(was[was.indexOf(t) - 1]) + 1, 0, t);
    }

    /** Once they're drawn: has them go there from where they were. */
    after() {
        const {strip, from} = this;
        this.slideBar();
        if (!from) return;
        for (const a of this.running) a.cancel();
        this.running = [];
        const els = this.elements;
        if (![...from.values()].some(Boolean)) return this.stop(); // the bar has only just come
        const {gap} = getComputedStyle(strip);
        for (const [t, el] of els) if (!this.tabs.includes(t)) el.style.display = "none";
        const to = this.to = this.widths();
        for (const [t, el] of els) {
            el.style.display = "";
            const [a, b] = [from.get(t) ?? 0, this.tabs.includes(t) ? to.get(t) ?? 0 : 0];
            if (a !== b) this.running.push(this.resize(el, a, b, !from.get(t) || !b, parseFloat(gap) || 0));
        }
        const last = this.running.at(-1);
        if (!last) return this.stop();
        last.finished.then(() => {
            this.stop();
            strip.showFront(); // all of it
        }, () => {}); // others have come or gone since
    }

    /**
     * @param {HTMLElement} el
     * @param {number} from @param {number} to in px
     * @param {boolean} whole from or to nothing at all, its padding and the gap after it too
     * @param {number} gap
     */
    resize(el, from, to, whole, gap) {
        const {paddingLeft, paddingRight} = getComputedStyle(el);
        const [none, all] = [{paddingLeft: 0, paddingRight: 0, marginRight: `${-gap}px`}, {paddingLeft, paddingRight, marginRight: 0}];
        const at = (/** @type {number} */ width) => ({
            flexGrow: 0, flexShrink: 0, flexBasis: "auto", minWidth: 0, width: `${width}px`,
            ...whole && {...width ? all : none, overflow: "clip", overflowClipMargin: "5px"},
        });
        return el.animate([at(from), at(to)], {duration: DURATION, easing: this.easing, fill: to ? "none" : "forwards"});
    }

    /** Where one tab has no bar, the bar comes from under what's above it, and goes there. */
    slideBar() {
        const {bar} = this.strip;
        const was = this.height;
        if (!bar || was === null) return;
        bar.classList.remove("leaving");
        const now = bar.offsetHeight;
        if (!was === !now) return;
        bar.classList.toggle("leaving", !now);
        // Only above it: a tab may be on its way from anywhere else.
        const hidden = {marginTop: `${-(now || was)}px`, clipPath: `inset(${now || was}px -100vw -100vh)`};
        const shown = {marginTop: 0, clipPath: "inset(0 -100vw -100vh)"};
        bar.animate(now ? [hidden, shown] : [shown, hidden], {duration: DURATION, easing: this.easing})
            .finished.then(() => bar.classList.remove("leaving"), () => {});
    }

    /** They're all where they're to be, now. */
    stop() {
        for (const a of this.running) a.cancel();
        this.running = [];
        const {strip} = this;
        if (!this.going.length) return;
        this.going = [];
        strip.requestUpdate();
    }

    /** The pointer has left: they're as wide as they'd be. */
    thaw() {
        if (!this.frozen || this.strip.drag) return;
        this.frozen = null;
        this.thawed = true;
        this.strip.requestUpdate();
    }

    /** The style of one that stays as wide as it was. @param {T} tab */
    width(tab) {
        const width = this.frozen?.get(tab);
        return width === undefined ? "" : `flex: none; width: ${width}px; `;
    }

    get easing() {
        return getComputedStyle(this.strip).getPropertyValue("--ease").trim();
    }

    /** What's drawn, by its tab. */
    get elements() {
        const els = /** @type {NodeListOf<HTMLElement>} */ (this.strip.querySelectorAll(".tab"));
        return new Map([...els].map((el, i) => [this.rows[i], el]));
    }

    widths() {
        return new Map([...this.elements].map(([t, el]) => [t, el.getBoundingClientRect().width]));
    }
}
