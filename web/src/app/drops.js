/**
 * Where a tab, or a session in the sidebar, may be let go of in the window but
 * in its own strip: another strip, the sidebar or its button, or a side of the
 * window, to have it beside the rest. Each shows that it would take it.
 *
 * @typedef {object} Dragged
 * @property {string} label
 * @property {import("../ui/choices.js").Choice} [row] the session's, if it's from the sidebar
 * @property {import("./page.js").Tab} [tab] or a tab
 * @property {Element} [from] what shows it where the pointer is, for it to go from there
 *
 * @typedef {{clientX: number, clientY: number}} Pointer
 */

/** How much of the window, from a side, is for having it there: between them, it's for a window of its own. */
const SIDE = 1 / 3;

export class Drops {
    /** @param {import("./app-window.js").AppWindow} page */
    constructor(page) {
        this.page = page;
        /** Shows which part of the window would have it. */
        this.here = document.createElement("div");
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
        if (taker?.el !== this.taker?.el) this.clear(taker?.el);
        if (taker?.el === this.here) this.page.pages.append(this.here);
        this.taker = taker;
        return taker?.el;
    }

    /** @param {Dragged} what */
    drop(what) {
        this.taker?.drop(what);
    }

    /** What shows it, if not a strip whose tab it is. */
    get shown() {
        const guest = this.page.panes.find(({strip}) => strip.offered !== undefined);
        return guest ? guest.strip.querySelector(".guest") ?? undefined : this.page.sessions.piece?.el;
    }

    /** It's over none of them now, or only one; or has been let go. @param {Element} [but] */
    clear(but) {
        const {panes, sessions} = this.page;
        for (const {strip, bar} of panes) if (bar !== but && strip.drag?.guest && this.taker) strip.offer(null);
        if (sessions !== but) sessions.offer(null);
        if (this.here !== but) this.here.remove();
        this.taker = undefined;
    }

    /**
     * @param {Dragged} what @param {Pointer} e @param {{x: number, y: number}} held @param {boolean} out
     * @returns {typeof this.taker}
     */
    find({label, tab, row, from}, e, held, out) {
        const {page} = this;
        const at = document.elementsFromPoint(e.clientX, e.clientY);
        const {sessions} = page;
        const here = row ?? (tab && page.canPutAside(tab) ? page.places.rowOf(tab) : undefined);
        if (sessions.docked && here && at.includes(sessions)) {
            sessions.offer({row: here, e, held, from});
            return {el: sessions, drop: () => {
                if (tab) page.putAside(tab);
                sessions.put();
            }};
        }
        sessions.offer(null);
        const button = tab && page.canPutAside(tab) && at.find((el) => el.matches(".sessions"));
        if (button) return {el: button, drop: () => page.putAside(tab)};
        if (!page.divides) return;

        const bar = at.find((el) => el.localName === "rag-tabbar");
        const own = tab && page.paneOf(tab), pane = page.panes.find((p) => p.bar === bar);
        if (pane && pane !== own) {
            const {strip} = pane;
            strip.offer({x: e.clientX, y: e.clientY, held, label, icon: tab?.icon ?? row?.icon, state: tab?.state ?? row?.state});
            return {el: pane.bar, drop: (what) => page.take({...what, from: this.shown}, pane, strip.offered)};
        }
        if (!out) return;

        const {left, top, bottom, width} = page.pages.getBoundingClientRect();
        const x = (e.clientX - left) / width;
        if (x < 0 || x > 1 || e.clientY < top || e.clientY > bottom) return;
        const side = page.split ? Number(x > page.at) : x < SIDE ? 0 : x > 1 - SIDE ? 1 : undefined;
        const there = side === undefined ? page.pane : page.split ? page.panes[side] : undefined;
        if (tab && there === own) return; // it's there already
        this.here.className = `dock-here ${side === undefined ? "whole" : side ? "right" : "left"}`;
        return {el: this.here, drop: (what) => page.take(what, there ?? page.addPane(side === 0))};
    }
}
