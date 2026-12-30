/**
 * <rag-sidebar>: the host's sessions that aren't in this window, at its side:
 * what the user has put aside, or has elsewhere. A click brings one into the
 * window; so does dragging it to where it's to be (drops.js), as a tab dragged
 * here is put aside. Nothing in it moves by itself: they stay in the order they
 * were put aside, and one that needs the user has a dot.
 */
import {LitElement, html, nothing} from "lit";
import {keepFocus} from "./buttons.js";
import {ChoiceList} from "./choices.js";
import {drag} from "./drag.js";

const WIDTH = {key: "sidebar-width", usual: 240, least: 160, most: 480};
const OPEN = "sidebar";

export class SidebarElement extends LitElement {
    /**
     * @param {import("./places.js").Places} places
     * @param {import("./drops.js").Drops} drops
     * @param {() => void} changed called as it opens or closes
     */
    constructor(places, drops, changed) {
        super();
        this.places = places;
        this.drops = drops;
        this.changed = changed;
        this.role = "complementary";
        this.ariaLabel = "Sessions";
        this.rows = new ChoiceList(this, "aside", (row) => row.run?.());
        this.rows.grab = (row, e) => this.grab(row, e);
        /** @type {HTMLElement | undefined} the row that goes with the pointer, as one's dragged */
        this.held = undefined;
        /** Whether the last press was to drag: letting go is a click too, which isn't meant. */
        this.dragged = false;
        this.addEventListener("click", (e) => this.dragged && e.stopPropagation(), true);
        this.resize(Number(localStorage.getItem(WIDTH.key)) || WIDTH.usual);
        this.addEventListener("mousedown", keepFocus);
    }

    createRenderRoot() {
        return this;
    }

    /** Whether it's to be there: for the next window too. */
    get open() {
        return localStorage.getItem(OPEN) === "open";
    }

    toggle() {
        localStorage.setItem(OPEN, this.open ? "" : "open");
        this.changed();
    }

    /** @param {number} width */
    resize(width) {
        this.width = Math.max(WIDTH.least, Math.min(WIDTH.most, width));
        localStorage.setItem(WIDTH.key, String(this.width));
        document.documentElement.style.setProperty("--sidebar-width", `${this.width}px`);
    }

    /** @param {import("./choices.js").Choice} row @param {PointerEvent} press */
    grab(row, press) {
        const {id = "", text} = row;
        this.dragged = false;
        if (press.button !== 0 || !id || this.places.shown.includes(id)) return; // another window has it: that's where a click goes
        const el = /** @type {HTMLElement} */ (press.currentTarget);
        const {left, top, width} = el.getBoundingClientRect();
        const held = {x: press.clientX - left, y: press.clientY - top};
        const from = {label: text, id};
        drag(press, {
            start: () => {
                this.dragged = true;
                this.held = /** @type {HTMLElement} */ (el.cloneNode(true));
                this.held.classList.add("held");
                this.held.style.width = `${width}px`;
                el.after(this.held); // for the style sheets, as if it were a row
                el.classList.add("lifted");
            },
            move: (e) => {
                const over = this.drops.over(from, e, held);
                if (!this.held) return;
                this.held.style.translate = `${e.clientX - held.x}px ${e.clientY - held.y}px`;
                this.held.hidden = over?.localName === "rag-tabs"; // it's a tab there
            },
            done: (e, dropped) => {
                this.held?.remove();
                this.held = undefined;
                el.classList.remove("lifted");
                if (dropped) this.drops.drop(from);
                this.drops.clear();
            },
        });
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        const {rows} = this;
        if (e.key === "ArrowDown") rows.move(1);
        else if (e.key === "ArrowUp") rows.move(-1);
        else if (e.key === "Enter" && rows.selected) rows.choose(rows.selected);
        else return;
        e.preventDefault();
    }

    /** Its edge is pressed. @param {PointerEvent} e */
    press(e) {
        if (e.button !== 0) return;
        const from = this.offsetWidth - e.clientX;
        drag(e, {move: (e) => this.resize(from + e.clientX), done() {}}, 0);
    }

    render() {
        const {rows, places} = this;
        // The heading is the sidebar's.
        rows.list(places.sessionRows().map(({group, ...row}) => row), false);
        return html`
            <h2>Not in this window</h2>
            <div class="rows" role="listbox" tabindex="0" aria-label="Sessions not in this window" aria-activedescendant=${rows.active} @keydown=${this.key}>
                ${rows.shown.length ? rows.rows() : nothing}
            </div>
            <div class="edge" role="separator" aria-orientation="vertical" aria-label="Sidebar's edge"
                @pointerdown=${this.press} @dblclick=${() => this.resize(WIDTH.usual)}></div>`;
    }
}

customElements.define("rag-sidebar", SidebarElement);
