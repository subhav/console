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
 */
import {LitElement, html, nothing} from "lit";
import {keepFocus} from "./buttons.js";
import {drag} from "./drag.js";
import {ring, symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {tip} from "./platform.js";

/** How far out of the strip a tab is dragged before it leaves it. */
const OUT = 32;

/** What a state is, said and on hover. */
const STATES = {"": "", busy: "Running", asking: "Waiting for input", done: "Finished", failed: "Failed"};

/** @template {TabLike} T */
export class TabStripElement extends LitElement {
    /**
     * @param {object} on
     * @param {(tab: T) => void} on.show
     * @param {(tab: T) => void} on.close
     * @param {(tab: T, to: number) => void} on.move to another place in the strip
     * @param {(tab: T, x: number, y: number) => void} on.moveOut of it: where it was let go, on the screen
     * @param {(tab: T, e: PointerEvent) => Element | undefined} on.over a button that would put it aside, if that's where it's dragged to
     * @param {(tab: T) => void} on.putAside let go there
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
        /**
         * The tab dragged: by how much, from where, and to where; whether
         * that's out of the strip, and over which button. Lefts and widths
         * are the tabs', as they were.
         * @type {{tab: T, by: number, down: number, from: number, to: number, out: boolean, over?: Element, lefts: number[], widths: number[]} | null}
         */
        this.drag = null;
        /** @type {Element | undefined} the button shown to take it */
        this.taking = undefined;
        this.className = "strip";
        this.role = "tablist";
        this.ariaLabel = "Tabs";
        // Pressing any of it leaves the focus where the user types.
        this.addEventListener("mousedown", keepFocus);
        this.addEventListener("wheel", (e) => (this.scrollLeft += e.deltaY), {passive: true});
    }

    createRenderRoot() {
        return this;
    }

    willUpdate() {
        // One has come or gone meanwhile, maybe the one dragged: it's called off.
        if (this.drag && this.drag.lefts.length !== this.tabs.length) this.drag = null;
    }

    updated() {
        this.classList.toggle("dragging", Boolean(this.drag));
        this.taking?.classList.remove("taking");
        this.taking = this.drag?.over;
        this.taking?.classList.add("taking");
        const front = this.querySelector(".tab.front");
        if (front !== this.shown) {
            this.shown = front;
            front?.scrollIntoView({block: "nearest", inline: "nearest"});
        }
    }

    /** @param {PointerEvent} e @param {T} tab */
    press(e, tab) {
        if (e.button !== 0 || /** @type {Element} */ (e.target).closest("button")) return;
        this.on.show(tab);
        if (this.tabs.length < 2) return; // it moves the window (title-bar.js)
        drag(e, {
            start: () => this.lift(tab),
            move: (now) => this.slide(now, now.clientX - e.clientX, now.clientY - e.clientY),
            done: (now, dropped) => this.release(now, dropped),
        });
    }

    /** @param {T} tab */
    lift(tab) {
        const from = this.tabs.indexOf(tab);
        if (from < 0) return; // it's gone since it was pressed
        const all = /** @type {HTMLElement[]} */ ([...this.querySelectorAll(".tab")]);
        this.drag = {tab, by: 0, down: 0, from, to: from, out: false, lefts: all.map((t) => t.offsetLeft), widths: all.map((t) => t.offsetWidth)};
    }

    /** @param {PointerEvent} e @param {number} by @param {number} down */
    slide(e, by, down) {
        const d = this.drag;
        if (!d) return;
        const strip = this.getBoundingClientRect();
        d.over = this.on.over(d.tab, e);
        d.out = Boolean(d.over) || e.clientY < strip.top - OUT || e.clientY > strip.bottom + OUT || e.clientX < -OUT || e.clientX > innerWidth + OUT;
        // Along the strip, no further than its ends.
        const last = d.lefts.length - 1;
        const end = d.lefts[last] + d.widths[last] - d.widths[d.from];
        const left = Math.max(d.lefts[0], Math.min(end, d.lefts[d.from] + by));
        d.by = left - d.lefts[d.from];
        // Where its middle is. The tabs are of one width, or nearly.
        const middle = left + d.widths[d.from] / 2;
        d.to = d.lefts.findIndex((l, i) => middle < l + d.widths[i] || i === last);
        // Out of it, wherever the pointer goes.
        if (d.out) d.by = by;
        d.down = d.out ? down : 0;
        this.requestUpdate();
    }

    /** @param {PointerEvent} e @param {boolean} dropped */
    release(e, dropped) {
        const d = this.drag;
        if (!d) return;
        this.drag = null;
        this.requestUpdate();
        if (!dropped) return;
        if (d.over) this.on.putAside(d.tab);
        else if (d.out) this.on.moveOut(d.tab, e.screenX, e.screenY);
        else if (d.to !== d.from) this.on.move(d.tab, d.to);
    }

    /**
     * How far a tab is moved aside while one's dragged.
     * @param {number} i
     */
    shift(i) {
        const d = this.drag;
        if (!d) return 0;
        if (i === d.from) return d.by;
        if (d.out) return 0;
        const step = d.lefts[1] - d.lefts[0];
        if (i > d.from && i <= d.to) return -step;
        if (i < d.from && i >= d.to) return step;
        return 0;
    }

    /** @param {T} tab @param {number} i */
    renderTab(tab, i) {
        const front = tab === this.front;
        const dragged = this.drag?.tab === tab;
        const by = this.shift(i), down = dragged && this.drag?.down || 0;
        const state = STATES[tab.state];
        return html`<div class="tab ${front ? "front" : ""} ${dragged ? "dragged" : ""} ${dragged && this.drag?.out ? "out" : ""} ${dragged && this.drag?.over ? "over" : ""}"
                role="tab" aria-selected=${String(front)} aria-label=${[tab.label, state].filter(Boolean).join(", ")} title=${tab.description}
                style=${by || down ? `transform: translate(${by}px, ${down}px)` : nothing}
                @pointerdown=${(/** @type {PointerEvent} */ e) => this.press(e, tab)}
                @auxclick=${(/** @type {MouseEvent} */ e) => e.button === 1 && this.on.close(tab)}
                @contextmenu=${(/** @type {MouseEvent} */ e) => {
                    e.preventDefault();
                    this.on.menu(tab, e);
                }}>
            <span class="state ${tab.state}">${tab.state === "busy"
                ? ring
                : symbol("console")}</span>
            <span class="label">${tab.label}</span>
            <button type="button" class="close" tabindex="-1" title=${tip("Close tab", keyFor("closeTab"))} aria-label="Close tab"
                @click=${() => this.on.close(tab)}>${symbol("close")}</button>
        </div>`;
    }

    render() {
        return this.tabs.map((tab, i) => this.renderTab(tab, i));
    }
}

customElements.define("rag-strip", TabStripElement);
