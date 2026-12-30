/**
 * Where a tab, or a session in the sidebar, may be let go of in the window but
 * in its own strip: another strip, the sidebar or its button, or a side of the
 * window, to have it beside the rest. Each shows that it would take it.
 *
 * @typedef {object} Dragged
 * @property {string} label
 * @property {string} [id] the session's, if it's from the sidebar
 * @property {import("./page.js").Tab} [tab] or a tab
 *
 * @typedef {{clientX: number, clientY: number}} Pointer
 */

/** How much of the window, from a side, is for having it there: between them, it's for a window of its own. */
const SIDE = 1 / 3;

export class Drops {
    /** @param {import("./app-window.js").AppWindow} page */
    constructor(page) {
        this.page = page;
        /** Shows which half of the window would have it. */
        this.half = document.createElement("div");
        /** @type {{el: Element, drop: (what: Dragged) => void} | undefined} what would take it now */
        this.taker = undefined;
    }

    /**
     * What would take it where the pointer is, which shows so; or nothing.
     * @param {Dragged} what
     * @param {Pointer} e
     * @param {{x: number, y: number}} held where on it the pointer is
     * @param {boolean} [out] of its own strip, by far enough that it's not one of those there
     */
    over(what, e, held, out = true) {
        const taker = this.find(what, e, held, out);
        if (taker?.el !== this.taker?.el) this.clear();
        if (taker?.el === this.half) this.page.pages.append(this.half);
        this.taker = taker;
        return taker?.el;
    }

    /** @param {Dragged} what */
    drop(what) {
        this.taker?.drop(what);
    }

    /** It's over none of them now, or has been let go. */
    clear() {
        for (const {strip} of this.page.halves) if (strip.drag?.guest && this.taker) strip.offer(null);
        this.page.sessions.offer(null);
        this.half.remove();
        this.taker = undefined;
    }

    /**
     * @param {Dragged} what @param {Pointer} e @param {{x: number, y: number}} held @param {boolean} out
     * @returns {typeof this.taker}
     */
    find({label, tab, id}, e, held, out) {
        const {page} = this;
        const at = document.elementsFromPoint(e.clientX, e.clientY);
        const {sessions} = page;
        if (sessions.docked && at.includes(sessions) && (id || tab && page.canPutAside(tab))) {
            sessions.offer(e.clientY, id);
            return {el: sessions, drop: () => {
                sessions.put(id ?? tab?.id ?? "");
                if (tab) page.putAside(tab);
            }};
        }
        const button = tab && page.canPutAside(tab) && at.find((el) => el.matches(".sessions"));
        if (button) return {el: button, drop: () => page.putAside(tab)};
        if (!page.divides) return;

        const bar = at.find((el) => el.localName === "rag-tabs");
        const half = page.halves.findIndex((h) => h.bar === bar);
        if (half >= 0 && !(tab && tab.half === half)) {
            const {strip} = page.halves[half];
            strip.offer({x: e.clientX, y: e.clientY, held, label});
            return {el: page.halves[half].bar, drop: (what) => page.take(what, half, strip.offered)};
        }
        if (!out) return;

        const {left, top, bottom, width} = page.pages.getBoundingClientRect();
        const x = (e.clientX - left) / width;
        if (x < 0 || x > 1 || e.clientY < top || e.clientY > bottom) return;
        const side = page.split ? Number(x > page.at) : x < SIDE ? 0 : x > 1 - SIDE ? 1 : undefined;
        if (tab && (side === undefined || page.split && tab.half === side)) return; // it's there already
        this.half.className = `dock-here ${side === undefined ? "whole" : side ? "right" : "left"}`;
        return {el: this.half, drop: (what) => page.take(what, side)};
    }
}
