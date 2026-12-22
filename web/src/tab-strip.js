/**
 * <rag-tabs>: the window's tabs, which are dragged to reorder them, and out
 * of the strip into a window of their own. In a window whose frame is the
 * page's to draw, they're in its title bar, with its buttons.
 *
 * @typedef {object} TabLike
 * @property {string} label
 * @property {string} description on hover
 * @property {"" | "busy" | "asking" | "done" | "failed"} state what's going
 *     on in it: a command that runs a while, or waits for an answer; and in
 *     one not in front, a command that has ended since it was
 */
import {LitElement, html, nothing} from "lit";
import {closeIcon, closeWindowIcon, consoleIcon, maximizeIcon, minimizeIcon, plusIcon, restoreIcon} from "./icons.js";
import {keyFor} from "./keymap.js";
import {keepFocus} from "./toast.js";

/** How far a pressed pointer moves, in px, before it drags. */
const DRAG = 5;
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
     * @param {() => void} on.new
     * @param {(tab: T, to: number) => void} on.move to another place in the strip
     * @param {(tab: T) => void} on.moveOut to a window of its own
     * @param {(tab: T, e: MouseEvent) => void} on.menu
     * @param {() => void} on.closeWindow
     * @param {import("./window.js").Frame} [frame]
     */
    constructor(on, frame) {
        super();
        this.on = on;
        this.frame = frame;
        /** @type {T[]} */
        this.tabs = [];
        /** @type {T | undefined} */
        this.front = undefined;
        /** @type {Element | null} the front tab, as last drawn */
        this.shown = null;
        this.maximized = false;
        /**
         * The tab dragged: from where, by how much, and to where; lefts and
         * widths are the tabs', as they were.
         * @type {{tab: T, el: HTMLElement, x: number, y: number, by: number, from: number, to: number, out: boolean,
         *     moving: boolean, lefts: number[], widths: number[]} | null}
         */
        this.drag = null;
        frame?.onMaximized((maximized) => {
            this.maximized = maximized;
            document.documentElement.classList.toggle("maximized", maximized);
            this.requestUpdate();
        });
        if (frame) this.classList.add("frame");
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    updated() {
        const {classList} = this;
        classList.toggle("alone", this.tabs.length === 1);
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
        if (this.tabs.length < 2) return;
        const el = /** @type {HTMLElement} */ (e.currentTarget);
        el.setPointerCapture(e.pointerId);
        const all = /** @type {HTMLElement[]} */ ([...this.querySelectorAll(".tab")]);
        const from = this.tabs.indexOf(tab);
        this.drag = {
            tab, el, x: e.clientX, y: e.clientY, by: 0, from, to: from, out: false, moving: false,
            lefts: all.map((t) => t.offsetLeft), widths: all.map((t) => t.offsetWidth),
        };
    }

    /** @param {PointerEvent} e */
    pointerMoved(e) {
        const d = this.drag;
        if (!d) return;
        const by = e.clientX - d.x;
        if (!d.moving && Math.hypot(by, e.clientY - d.y) < DRAG) return;
        d.moving = true;
        const strip = this.getBoundingClientRect();
        d.out = e.clientY < strip.top - OUT || e.clientY > strip.bottom + OUT || e.clientX < -OUT || e.clientX > innerWidth + OUT;
        // Along the strip, no further than its ends.
        const last = d.lefts.length - 1;
        const end = d.lefts[last] + d.widths[last] - d.widths[d.from];
        const left = Math.max(d.lefts[0], Math.min(end, d.lefts[d.from] + by));
        d.by = left - d.lefts[d.from];
        // Where its middle is. The tabs are of one width, or nearly.
        const middle = left + d.widths[d.from] / 2;
        d.to = d.lefts.findIndex((l, i) => middle < l + d.widths[i] || i === last);
        this.requestUpdate();
    }

    /** @param {boolean} dropped rather than given up */
    release(dropped) {
        const d = this.drag;
        this.drag = null;
        if (!d?.moving) return;
        this.requestUpdate();
        if (!dropped) return;
        if (d.out) this.on.moveOut(d.tab);
        else if (d.to !== d.from) this.on.move(d.tab, d.to);
    }

    /**
     * How far a tab is moved aside while one's dragged.
     * @param {number} i
     */
    shift(i) {
        const d = this.drag;
        if (!d?.moving) return 0;
        if (i === d.from) return d.by;
        if (d.out) return 0;
        const step = d.widths[d.from];
        if (i > d.from && i <= d.to) return -step;
        if (i < d.from && i >= d.to) return step;
        return 0;
    }

    /** @param {T} tab @param {number} i */
    renderTab(tab, i) {
        const front = tab === this.front;
        const dragged = this.drag?.moving && this.drag.tab === tab;
        const by = this.shift(i);
        const state = STATES[tab.state];
        return html`<div class="tab ${front ? "front" : ""} ${dragged ? "dragged" : ""} ${dragged && this.drag?.out ? "out" : ""}"
                role="tab" aria-selected=${String(front)} aria-label=${[tab.label, state].filter(Boolean).join(", ")} title=${tab.description}
                style=${by ? `transform: translateX(${by}px)` : nothing}
                @pointerdown=${(/** @type {PointerEvent} */ e) => this.press(e, tab)}
                @pointermove=${(/** @type {PointerEvent} */ e) => this.pointerMoved(e)}
                @pointerup=${() => this.release(true)}
                @pointercancel=${() => this.release(false)}
                @auxclick=${(/** @type {MouseEvent} */ e) => e.button === 1 && this.on.close(tab)}
                @contextmenu=${(/** @type {MouseEvent} */ e) => {
                    e.preventDefault();
                    this.on.menu(tab, e);
                }}>
            <span class="state ${tab.state}">${tab.state === "busy"
                ? html`<svg class="ring" viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="8" cy="8" r="6.5"/></svg>`
                : consoleIcon}</span>
            <span class="label">${tab.label}</span>
            <button type="button" class="close" tabindex="-1" title=${`Close (${keyFor("window", "closeTab")})`} aria-label="Close tab"
                @click=${() => this.on.close(tab)}>${closeIcon}</button>
        </div>`;
    }

    render() {
        const {frame} = this;
        // Pressing any of it leaves the focus where the user types.
        return html`
            <div class="strip ${this.drag?.moving ? "dragging" : ""}" role="tablist" aria-label="Tabs" @mousedown=${keepFocus}
                @wheel=${(/** @type {WheelEvent} */ e) => (/** @type {HTMLElement} */ (e.currentTarget).scrollLeft += e.deltaY)}>
                ${this.tabs.map((tab, i) => this.renderTab(tab, i))}
            </div>
            <button type="button" class="new" tabindex="-1" title=${`New tab (${keyFor("window", "newTab")})`} aria-label="New tab"
                @mousedown=${keepFocus} @click=${() => this.on.new()}>${plusIcon}</button>
            <div class="rest"></div>
            ${frame ? html`<div class="caption" @mousedown=${keepFocus}>
                <button type="button" tabindex="-1" aria-label="Minimize" @click=${() => frame.minimize()}>${minimizeIcon}</button>
                <button type="button" tabindex="-1" aria-label=${this.maximized ? "Restore" : "Maximize"} @click=${() => frame.maximize()}>${this.maximized ? restoreIcon : maximizeIcon}</button>
                <button type="button" tabindex="-1" class="close-window" aria-label="Close" @click=${() => this.on.closeWindow()}>${closeWindowIcon}</button>
            </div>` : nothing}`;
    }
}

customElements.define("rag-tabs", TabStripElement);
