/**
 * <rag-strip>: tabs in a row, which are dragged to reorder them, and out of
 * it. It knows nothing of where it is: the window's are in its <rag-tabs>
 * (tab-bar.js).
 *
 * @typedef {object} TabLike
 * @property {string} label
 * @property {string} description on hover
 * @property {"" | "busy" | "asking" | "done" | "failed"} state what's going
 *     on in it: a command that runs a while, or waits for an answer; and in
 *     one not in front, a command that has ended since it was
 * @property {"console" | "agent" | "file" | "output" | "variables"} icon what's in it
 */
import {LitElement, html, nothing} from "lit";
import {repeat} from "lit/directives/repeat.js";
import {drag} from "./drag.js";
import {ring, symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {lookOf} from "./piece.js";
import {tip} from "./platform.js";
import {TabMotion} from "./tab-motion.js";

/** How far out of the strip a tab is dragged before it leaves it. */
const OUT = 32;

/** How wide a tab is out of it, at most: where they fill the strip, one can be as wide as the window. */
const PIECE = 200;

const steady = matchMedia("(prefers-reduced-motion: reduce)");

/** Does something once what's to be drawn now can be seen: neither the app nor the page stops drawing a tab before the other has. @param {() => void} then */
const drawn = (then) => requestAnimationFrame(() => requestAnimationFrame(then));

/** A tab as wide as this, whatever room there is. @param {number} width in px @returns {Keyframe} */
const fixed = (width) => ({flexGrow: 0, flexShrink: 0, flexBasis: "auto", minWidth: 0, width: `${width}px`});

/** What a state is, said and on hover. */
const STATES = {"": "", busy: "Running", asking: "Waiting for input", done: "Finished", failed: "Failed"};

/**
 * The tab dragged. It's taken out of the row, and goes with the pointer; the
 * others make room for it where it would be, by their margins, which the style
 * sheet animates.
 * @typedef {object} Drag
 * @property {any} tab
 * @property {boolean} [guest] it's another window's, shown here as it would be
 * @property {number} count how many tabs there were
 * @property {number} from which it was
 * @property {number} to which it would be
 * @property {boolean} out of the strip: there's no room for it then
 * @property {Element} [over] what else would take it
 * @property {number} first where the first tab is, in the strip
 * @property {number} step from one tab to the next; they're of one width, or nearly
 * @property {{x: number, y: number}} held where in the tab it's held
 * @property {DOMRect} rest where and how large it was, in the strip
 * @property {{left: number, top: number, width: number}} at where it is now
 * @property {boolean} [pictured] the app has a picture of it, to show where it's apart
 * @property {boolean} [apart] some of it is outside the window, or the app drags it: that's shown
 * @property {boolean} [gone] and it isn't drawn here
 * @property {Pointer} [pointer] where that was last
 */

/** @typedef {{x: number, y: number, held: {x: number, y: number}, apart?: boolean}} At where the pointer has a tab: from the window's corner, and from the tab's */

/** @typedef {{clientX: number, clientY: number}} Pointer where it is in the window */

/** @template {TabLike} T */
export class TabStripElement extends LitElement {
    /**
     * @param {object} on
     * @param {(tab: T) => void} on.show
     * @param {(tab: T) => void} on.close
     * @param {(tab: T, to: number) => void} on.move to another place in the strip
     * @param {(tab: T | null, at?: At) => void} on.carry out of it; null: it's back
     * @param {(tab: HTMLElement, width: number, held: {x: number, y: number}) => Promise<void>} [on.picture] has the app have one, for where it's apart
     * @param {boolean} [on.drags] the app then drags it itself, out of the strip: see dragged
     * @param {(tab: T, at: At) => void} on.moveOut of it: where it was let go
     * @param {(tab: T, e: Pointer, held: {x: number, y: number}, out: boolean, from: Element) => Element | undefined} on.over what else in the window
     *     would take it, if that's where it's dragged to: out, or still along the strip. It shows that it would, going on from how it is here
     * @param {() => Element | undefined} on.shown what shows it there, if something does
     * @param {(tab: T, from: Element) => void} on.drop let go there
     * @param {() => void} on.off it's no longer over it, or has been let go
     * @param {(tab: T) => boolean} on.only whether it's all the window has: it moves the window then (title-bar.js)
     * @param {(tab: T, e: MouseEvent) => void} on.menu
     */
    constructor(on) {
        super();
        this.on = on;
        /** @type {T[]} */
        this.tabs = [];
        /** @type {T | undefined} */
        this.front = undefined;
        /** @type {Element | null} the front tab, as last drawn */
        this.shown = null;
        /** @type {Drag | null} */
        this.drag = null;
        /** Lets go of the pointer that drags it. */
        this.letGo = () => {};
        /** @type {Element | undefined} the button shown to take it */
        this.taking = undefined;
        /** @type {{tab: T, at: DOMRect, look?: Keyframe, widths?: Map<T, number>} | null} one about to be somewhere else at once: where it was, and how, and how wide the others were, to go there from */
        this.moved = null;
        /** @type {Animation | null} the last to do so */
        this.leaping = null;
        /** @type {TabMotion<T>} how they come and go */
        this.motion = new TabMotion(this);
        this.className = "strip";
        this.role = "tablist";
        this.ariaLabel = "Tabs";
        this.addEventListener("pointerleave", () => this.motion.thaw());
        this.addEventListener("wheel", (e) => (this.scrollLeft += e.deltaY), {passive: true});
        this.addEventListener("scroll", () => this.fade());
        new ResizeObserver(() => this.fade()).observe(this);
    }

    createRenderRoot() {
        return this;
    }

    willUpdate() {
        // One has come or gone meanwhile, maybe the one dragged: it's called off.
        const d = this.drag;
        if (d && d.count !== this.all.length) {
            this.drag = null;
            if (d.out && !d.guest) this.on.carry(null);
        }
        this.motion.before();
    }

    updated() {
        const {classList} = this;
        this.bar?.classList.toggle("alone", this.all.length < 2);
        if (!this.drag) classList.remove("dragging", "parting");
        else if (!classList.contains("dragging")) {
            classList.add("dragging");
            // The room it had is there from the start: only from now on do they move. Another window's had none.
            if (!this.drag.guest) this.offsetWidth;
            classList.add("parting");
        }
        this.motion.after();
        this.arrive();
        this.taking?.classList.remove("taking");
        this.taking = this.drag?.over;
        this.taking?.classList.add("taking");
        const front = this.querySelector(".tab.front");
        if (front !== this.shown && !this.drag) { // which may be anywhere
            this.shown = front;
            this.showFront();
        }
    }

    showFront() {
        this.shown?.scrollIntoView({block: "nearest", inline: "nearest"});
        this.fade();
    }

    /** Says at which ends there are more tabs than it has room for: they fade there, by the style sheet. */
    fade() {
        if (this.classList.contains("landing")) return; // what's on its way isn't more of them
        const {scrollLeft, scrollWidth, clientWidth, classList} = this;
        classList.toggle("more-before", scrollLeft > 1);
        classList.toggle("more-after", scrollLeft + clientWidth < scrollWidth - 1);
    }

    /** @param {PointerEvent} e @param {T} tab */
    press(e, tab) {
        if (e.button !== 0 || /** @type {Element} */ (e.target).closest("button")) return;
        this.on.show(tab);
        if (this.on.only(tab)) return;
        this.letGo = drag(e, {
            start: () => this.lift(e, tab),
            move: (now) => this.slide(now),
            done: (now, dropped) => this.release(now, dropped),
        });
    }

    /** @param {PointerEvent} e as it was pressed @param {T} tab */
    lift(e, tab) {
        if (this.drag) { // another's, that has just left
            this.drag = null;
            this.requestUpdate();
            this.performUpdate();
        }
        const from = this.tabs.indexOf(tab);
        const all = this.elements;
        const el = all[from];
        if (!el) return; // it's gone since it was pressed
        // Measured where they stay, not on their way there from the last drag.
        for (const t of all) for (const a of t.getAnimations()) a.finish();
        const {left, top} = el.getBoundingClientRect();
        const rest = new DOMRect(el.offsetLeft, el.offsetTop, el.offsetWidth, el.offsetHeight);
        /** @type {Drag} */
        const d = this.drag = {
            tab, from, to: from, out: false, rest, held: {x: e.clientX - left, y: e.clientY - top},
            count: all.length, first: all[0].offsetLeft, step: all.length > 1 ? all[1].offsetLeft - all[0].offsetLeft : rest.width,
            at: {left: rest.x, top: rest.y, width: rest.width},
        };
        // The app has only a mouse's pointer to go by.
        if (e.pointerType === "mouse") this.on.picture?.(el, this.piece(d), this.heldOut(d)).then(() => (d.pictured = true), console.warn);
    }

    /** How wide it is out of the strip. @param {Drag} d */
    piece({rest}) {
        return Math.min(rest.width, PIECE);
    }

    /** Where it's held out of it: as far along as in it. @param {Drag} d */
    heldOut(d) {
        return {x: d.held.x * this.piece(d) / d.rest.width, y: d.held.y};
    }

    /**
     * The app drags it from now on (null), and says where it is, or was let go:
     * the page has no more of the pointer.
     * @param {import("./app-protocol").Dragged | null} at
     */
    dragged(at) {
        if (!at) return this.letGo();
        const e = {clientX: at.x, clientY: at.y};
        if (at.end) this.release(e, at.end === "dropped");
        else this.slide(e);
    }

    /** @param {Pointer} e */
    slide(e) {
        const d = this.drag;
        if (!d) return;
        const strip = this.getBoundingClientRect();
        const left = e.clientY < strip.top - OUT || e.clientY > strip.bottom + OUT || e.clientX < -OUT || e.clientX > innerWidth + OUT;
        const el = this.elements[d.from];
        const shown = d.over && this.on.shown();
        const from = shown && lookOf(shown);
        const over = el && this.on.over(d.tab, e, this.heldOut(d), left, el);
        const out = Boolean(over) || left;
        const carried = d.out && !d.over;
        if (out !== d.out || from && !over) this.leap(d.tab, from);
        Object.assign(d, {over, out, pointer: e});
        const x = e.clientX - strip.left, y = e.clientY - strip.top;
        if (out) {
            const held = this.heldOut(d);
            d.at = {left: x - held.x, top: y - held.y, width: this.piece(d)};
        } else this.along(d, x);
        this.handOver(d, e);
        if (out && !over) this.on.carry(d.tab, this.pointer(d, e));
        else if (carried) drawn(() => (!d.out || d.over) && this.on.carry(null));
        this.requestUpdate();
    }

    /** @param {Drag} d @param {Pointer} e @returns {At} */
    pointer(d, e) {
        return {x: e.clientX, y: e.clientY, held: this.heldOut(d), apart: d.apart};
    }

    /**
     * Has it be drawn by the app if some of it would be outside the window, or
     * it's what drags it, once it has come to the pointer; or else here.
     * @param {Drag} d @param {Pointer} e
     */
    handOver(d, e) {
        const {x, y} = this.heldOut(d);
        const left = e.clientX - x, top = e.clientY - y;
        const inside = left >= 0 && top >= 0 && left + this.piece(d) <= innerWidth && top + d.rest.height <= innerHeight;
        const apart = Boolean(d.pictured && d.out && !d.over && (!inside || this.on.drags && (d.apart || !this.moved && this.leaping?.playState !== "running")));
        if (apart === Boolean(d.apart)) return;
        d.apart = apart;
        d.gone = false;
        // Here too till the app's is there.
        if (apart) drawn(() => {
            d.gone = d.apart;
            this.requestUpdate();
        });
    }

    /** Has a tab be along the strip, no further than its ends. @param {Drag} d @param {number} x the pointer, in the strip */
    along(d, x) {
        const {first, step, count, rest} = d;
        const left = Math.max(first, Math.min(first + step * (count - 1), x - d.held.x));
        d.at = {left, top: rest.y, width: rest.width};
        d.to = Math.round((left - first) / step);
    }

    /**
     * Shows a tab of another window's, dragged over this one, as if it were one
     * of these; or no more, and they close up.
     * @param {(At & {label: string, icon?: TabLike["icon"], state?: TabLike["state"]}) | null} offered
     */
    offer(offered) {
        let d = this.drag;
        if (d && !d.guest) return;
        if (!offered) {
            if (!d) return;
            d.out = true;
            setTimeout(() => {
                if (this.drag !== d || !d?.out) return;
                this.drag = null;
                this.requestUpdate();
            }, 200); // once they have
        } else {
            const {x, y, held} = offered;
            const come = !d || d.out;
            d ??= this.drag = this.guest(offered);
            d.out = false;
            d.held = {x: Math.min(held.x, d.rest.width), y: held.y};
            this.along(d, x - this.getBoundingClientRect().left);
            if (come) this.moved = {tab: d.tab, at: new DOMRect(x - d.held.x, y - held.y)}; // from the pointer
        }
        this.requestUpdate();
    }

    /** What it's in, which is styled by whether there's one alone. */
    get bar() {
        return /** @type {HTMLElement | null} */ (this.closest("rag-tabs"));
    }

    /** One like the last here, as wide as they'd be with one more. @param {{label: string, icon?: TabLike["icon"], state?: TabLike["state"]}} what @returns {Drag} */
    guest({label, icon = "console", state = ""}) {
        this.bar?.classList.remove("alone"); // some don't show it then: it's to be measured
        const {elements} = this, n = elements.length;
        const el = elements[n - 1];
        const first = elements[0].offsetLeft;
        const gap = n > 1 ? el.offsetLeft - elements[n - 2].offsetLeft - elements[n - 2].offsetWidth : 0;
        const free = this.bar?.querySelector(".rest")?.clientWidth ?? 0;
        const step = Math.min(el.offsetWidth + gap, (el.offsetLeft - first + el.offsetWidth + gap + free) / (n + 1));
        const rest = new DOMRect(0, el.offsetTop, step - gap, el.offsetHeight);
        return {
            guest: true, tab: {label, icon, state, description: ""}, count: n + 1, from: n, to: n, out: false,
            first, step, rest, held: {x: 0, y: 0}, at: {left: 0, top: rest.y, width: rest.width},
        };
    }

    /** Which another window's would be, if there's one shown. */
    get offered() {
        const d = this.drag;
        return d?.guest && !d.out ? d.to : undefined;
    }

    /** The tabs, and another window's, last. @returns {T[]} */
    get all() {
        return this.drag?.guest ? [...this.tabs, this.drag.tab] : this.tabs;
    }

    /** @param {Pointer} e @param {boolean} dropped */
    release(e, dropped) {
        const d = this.drag;
        if (!d) return;
        if (dropped) this.slide(e); // where it is: WebKitGTK's last move, as it's let go outside the window, is at the window's edge
        const shown = d.over && this.on.shown();
        const el = shown ?? this.elements[d.from];
        this.leap(d.tab, shown && lookOf(shown));
        this.drag = null;
        this.requestUpdate();
        if (!dropped) {
            if (d.out && !d.over) this.on.carry(null);
        } else if (d.over && el) this.on.drop(d.tab, el);
        else if (d.out) this.on.moveOut(d.tab, this.pointer(d, e));
        else if (d.to !== d.from) this.on.move(d.tab, d.to);
        this.on.off();
    }

    /** The tabs' elements, in order; but for those on their way out. */
    get elements() {
        return /** @type {HTMLElement[]} */ ([...this.querySelectorAll(".tab:not(.going)")]);
    }

    /**
     * A tab is about to be elsewhere, or here: it goes there from where it is.
     * @param {T} tab
     * @param {import("./piece.js").Look} [from] that, if it isn't here, or something else shows it
     */
    leap(tab, from) {
        const el = this.elements[this.tabs.indexOf(tab)];
        from ??= el && lookOf(el);
        if (from) this.moved = {tab, ...from, widths: this.motion.widths()};
    }

    /** Has the tab that has moved go to where it's now drawn, from where it was. */
    arrive() {
        const {moved, drag: d} = this;
        this.moved = null;
        const el = moved && this.elements[this.all.indexOf(moved.tab)];
        if (!el || steady.matches) return;
        const go = (/** @type {HTMLElement} */ el, /** @type {Keyframe} */ from, /** @type {Keyframe} */ to = {}) =>
            el.animate([from, to], {duration: 200, easing: "cubic-bezier(0, 0, 0, 1)"});
        // The others are to be as wide as they are now, from what they were.
        const now = this.motion.widths();
        for (const [t, other] of this.motion.elements) {
            const [from, to] = [moved.widths?.get(t), now.get(t)];
            if (other !== el && from && to && Math.abs(from - to) > 1) go(other, fixed(from), fixed(to));
        }
        // Back in the row, it's as large as there again. Let go, its place there
        // opens for it as it grows, or it would be off the end.
        const width = d ? d.at.width : now.get(moved.tab) ?? 0;
        const {height} = el.getBoundingClientRect();
        if (moved.look && (d?.out ? moved.at.height !== height : moved.at.width !== width)) {
            go(el, {...moved.look, ...fixed(moved.at.width), height: `${moved.at.height}px`, marginRight: d ? 0 : `${-moved.at.width}px`},
                {...fixed(width), height: `${height}px`, marginRight: 0});
        }
        const {left, top} = el.getBoundingClientRect();
        // From out of the strip, which is cut off there: nor is it then.
        const strip = this.getBoundingClientRect();
        const away = moved.at.top < strip.top - OUT || moved.at.bottom > strip.bottom + OUT || moved.at.right < strip.left;
        const leaping = this.leaping = go(el, {translate: `${moved.at.left - left}px ${moved.at.top - top}px`}, {translate: "0 0"});
        if (away && !d) {
            this.classList.add("landing");
            leaping.finished.catch(() => {}).then(() => {
                if (this.leaping !== leaping) return;
                this.classList.remove("landing");
                this.showFront();
            });
        }
        // The app may take it from there.
        this.leaping.finished.then(() => {
            if (this.drag && this.drag === d && d.out && !d.over && d.pointer) this.slide(d.pointer);
        }, () => {});
    }

    /**
     * Where a tab is while one's dragged: that one, with the pointer; and the
     * others, with room for it before the one it would be before, or after them all.
     * @param {number} i
     */
    place(i) {
        const d = this.drag;
        if (!d) return "";
        if (i === d.from) return `left: ${d.at.left}px; top: ${d.at.top}px; width: ${d.at.width}px; height: ${d.rest.height}px; transform-origin: ${d.held.x * d.at.width / d.rest.width}px ${d.held.y}px`;
        if (d.out) return "";
        const at = i < d.from ? i : i - 1;
        if (at === d.to) return `margin-left: ${d.step}px`;
        return at === d.count - 2 && d.to === d.count - 1 ? `margin-right: ${d.step}px` : "";
    }

    /** @param {T} tab */
    renderTab(tab) {
        const i = this.all.indexOf(tab); // -1: it's going
        const front = tab === (this.offered === undefined ? this.front : this.drag?.tab); // as it will be, once here
        const dragged = this.drag?.tab === tab;
        const state = STATES[tab.state];
        return html`<div class="tab ${i < 0 ? "going" : ""} ${front ? "front" : ""} ${dragged ? "dragged" : ""} ${dragged && this.drag?.out ? "out" : ""} ${dragged && this.drag?.over ? `over over-${this.drag.over.localName}` : ""} ${dragged && this.drag?.guest ? "guest" : ""} ${dragged && this.drag?.gone ? "gone" : ""}"
                role="tab" aria-selected=${String(front)} aria-label=${[tab.label, state].filter(Boolean).join(", ")} title=${tab.description}
                style=${this.motion.width(tab) + this.place(i) || nothing}
                @pointerdown=${(/** @type {PointerEvent} */ e) => this.press(e, tab)}
                @auxclick=${(/** @type {MouseEvent} */ e) => e.button === 1 && this.on.close(tab)}
                @contextmenu=${(/** @type {MouseEvent} */ e) => {
                    e.preventDefault();
                    this.on.menu(tab, e);
                }}>
            <span class="state ${tab.state}">${tab.state === "busy"
                ? ring
                : symbol(tab.icon)}</span>
            <span class="label">${tab.label}</span>
            <button type="button" class="close" tabindex="-1" title=${tip("Close tab", keyFor("closeTab"))} aria-label="Close tab"
                @click=${() => this.on.close(tab)}>${symbol("close")}</button>
        </div>`;
    }

    render() {
        return repeat(this.motion.rows, (tab) => tab, (tab) => this.renderTab(tab));
    }
}

customElements.define("rag-strip", TabStripElement);
