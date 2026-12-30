/**
 * What's in the user's hand between the sidebar and the tabs: a session, that
 * goes with the pointer. Over the sidebar it's a row, as it would be there,
 * and elsewhere it's shaped as a tab; it changes from one to the other as it
 * goes, and once it's let go of, goes to its place. In a strip it's a tab of
 * that's (tab-strip.js), and this is out of sight.
 *
 * @typedef {{at: DOMRect, look: Keyframe}} Look where something is, and how it's drawn, for what takes its place to go from
 */

/** How large it is as a tab: as one out of its strip (tab-strip.js). */
const TAB = {width: 200, height: 32};

const steady = matchMedia("(prefers-reduced-motion: reduce)");

export class Piece {
    /**
     * @param {HTMLElement} row the row it is over the sidebar
     * @param {{x: number, y: number}} held where on it the pointer is
     * @param {Look} [from] what it takes the place of, if not the row
     */
    constructor(row, held, from) {
        this.held = held;
        this.row = {width: row.offsetWidth, height: row.offsetHeight};
        const el = this.el = /** @type {HTMLElement} */ (row.cloneNode(true));
        el.removeAttribute("id");
        el.setAttribute("aria-hidden", "true");
        el.classList.remove("held", "away");
        el.classList.add("piece");
        el.popover = "manual"; // over all, and placed by the window
        row.closest("rag-sessions")?.append(el);
        el.showPopover();
        this.width = 0;
        el.classList.toggle("tab", Boolean(from));
        this.size(from?.at ?? this.row);
        el.offsetWidth; // it changes from that
    }

    /** @param {"row" | "tab"} shape */
    be(shape) {
        this.el.classList.toggle("tab", shape === "tab");
        this.size(shape === "row" ? this.row : {...TAB, height: Math.min(TAB.height, this.row.height)}); // its text stays in the middle
    }

    /** @param {{width: number, height: number}} size */
    size({width, height}) {
        this.width = width;
        Object.assign(this.el.style, {width: `${width}px`, height: `${height}px`});
    }

    /** Where the pointer is: it's held where it was, or if it's no longer that wide, by its end. @param {{clientX: number, clientY: number}} e */
    move(e) {
        const x = Math.min(this.held.x, this.width - 30);
        this.el.style.translate = `${e.clientX - x}px ${e.clientY - Math.min(this.held.y, TAB.height - 6)}px`;
    }

    get look() {
        return lookOf(this.el);
    }

    /** Goes to where a row is, and is gone. @param {HTMLElement | undefined} row */
    async land(row) {
        const {el} = this;
        if (row && !steady.matches) {
            const {left, top} = row.getBoundingClientRect();
            el.classList.add("landing");
            this.row = {width: row.offsetWidth, height: row.offsetHeight};
            this.be("row");
            el.style.translate = `${left}px ${top}px`;
            el.offsetWidth; // it's on its way
            await Promise.allSettled(el.getAnimations().map((a) => a.finished));
        }
        el.remove();
    }

    remove() {
        this.el.remove();
    }
}

/** @param {Element} el @returns {Look} */
export function lookOf(el) {
    const {backgroundColor, borderRadius, boxShadow} = getComputedStyle(el);
    return {at: el.getBoundingClientRect(), look: {backgroundColor, borderRadius, boxShadow}};
}
