/**
 * The sessions button's list: the host's sessions that aren't in this window,
 * what the user has put aside, or has elsewhere. It's a menu; or, as an
 * experiment, the window's sidebar: it slides out from the side, and pushes
 * the console over; or in a narrow window, slides out over it, till a click
 * elsewhere. It's the same list from the same place, and the button that opens
 * it stays where it is, to close it.
 *
 * A row in it can be dragged to where the session is to be (drops.js), as a
 * tab can be to a place among the rows. What's dragged has an empty place where
 * it would go, and the others make way (piece.js is what's in the hand). Nothing
 * in it moves by itself: each stays where the user put it, or saw it last.
 *
 * @typedef {import("../ui/choices.js").Choice} Choice
 */
import {html} from "lit";
import {drag, lookOf} from "../ui/drag.js";
import {PickerElement} from "../ui/picker.js";
import {Piece} from "./piece.js";
import {trying} from "./settings-file.js";

const WIDTH = {key: "sidebar-width", usual: 264, least: 180, most: 480};
const OPEN = "sidebar";
/** How it slides out, and back: --slide-out, in window.css, too. */
const SLIDE = {duration: 280, easing: "cubic-bezier(0.1, 0.75, 0.2, 1)"};
/** How its rows make way. */
const WAY = {duration: 180, easing: "cubic-bezier(0, 0, 0, 1)"};
/** Whether there's room for it and the console: if not, it folds by itself. */
const roomy = matchMedia("(min-width: 820px)");

const root = document.documentElement;
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");

export class SessionsElement extends PickerElement {
    /**
     * @param {import("./places.js").Places} places
     * @param {import("./drops.js").Drops} drops
     * @param {() => HTMLElement[]} beside what's to its right as a sidebar, which makes room for it
     */
    constructor(places, drops, beside) {
        super("Sessions", () => this.inOrder(places.sessionRows()), {box: false, none: "No other sessions"});
        this.id = "sessions";
        this.places = places;
        this.drops = drops;
        this.beside = beside;
        this.docked = false;
        /** @type {string[]} their ids, as they were last shown, or put */
        this.order = [];
        /** @type {{row: Choice, at?: number, ours: boolean} | null} what's dragged, and where among the rest it would go, if it's over them; whether it's from here */
        this.dragging = null;
        /** @type {Piece | null} and what shows it */
        this.piece = null;
        /** @type {string | undefined} what's on its way to its place */
        this.landing = undefined;
        /** @type {Map<string, DOMRect> | null} where they were, as last drawn, if they're to go from there */
        this.were = null;
        this.list.grab = (row, e) => this.grab(row, e);
        /** Whether the last press was to drag: letting go is a click too, which isn't meant. */
        this.dragged = false;
        this.addEventListener("click", (e) => this.dragged && e.stopPropagation(), true);
        this.resize(Number(localStorage.getItem(WIDTH.key)) || WIDTH.usual);
        roomy.addEventListener("change", () => this.settle());
    }

    get open() {
        return this.docked || super.open;
    }

    get picks() {
        return !this.docked;
    }

    /** Whether it's a sidebar now, if it's open; or something over the console. */
    get pushes() {
        return trying("sidebar") && roomy.matches;
    }

    /** Has it out, if it was left so and there's room; or folded. */
    settle() {
        this.dock(this.pushes && localStorage.getItem(OPEN) === "open");
    }

    toggle() {
        if (!this.pushes) return this.togglePopover();
        localStorage.setItem(OPEN, this.docked ? "" : "open");
        this.settle();
    }

    /** It's over the console, by the style sheets, or else a menu. @param {HTMLElement} button */
    under(button) {
        if (trying("sidebar")) this.classList.add("over");
        else super.under(button);
    }

    /**
     * Slides it out as the sidebar, or folds it. What's beside it slides in
     * one piece, and is laid out only once, as a console tells its program
     * each size it has.
     * @param {boolean} on
     */
    dock(on) {
        if (on === this.docked) return;
        const moves = trying("sidebar") && !reducedMotion.matches && this.places.others !== null;
        if (super.open) this.hidePopover();
        this.docked = on;
        root.classList.toggle("docked", on);
        // Only as much of it is there as what's over it has left: that may let it show through.
        const slide = (/** @type {string[]} */ translate) => {
            this.animate({clipPath: translate.map((x) => `inset(0 calc(100% - ${x}) 0 0)`)}, SLIDE);
            return Promise.allSettled(this.beside().map((el) => el.animate({translate}, SLIDE).finished));
        };
        if (on) {
            this.removeAttribute("popover");
            this.listing = true;
            this.list.forget();
            this.classList.remove("under", "over");
            this.classList.add("docked");
            this.removeAttribute("style");
            const laid = () => root.classList.toggle("with-sidebar", this.docked);
            // It's where it'll be, with the rest over it, still as wide.
            if (moves) slide(["0px", `${this.width}px`]).then(laid);
            else laid();
        } else {
            root.classList.remove("with-sidebar");
            const folded = () => {
                if (this.docked) return; // out again meanwhile
                this.classList.remove("docked");
                this.popover = "auto";
                this.listing = false;
                this.requestUpdate();
            };
            if (moves) slide([`${this.width}px`, "0px"]).then(folded);
            else folded();
        }
        this.requestUpdate();
        this.places.on.change();
    }

    /** @param {number} width */
    resize(width) {
        this.width = Math.max(WIDTH.least, Math.min(WIDTH.most, width));
        localStorage.setItem(WIDTH.key, String(this.width));
        root.style.setProperty("--sidebar-width", `${this.width}px`);
    }

    /**
     * Those that were here where they were, and others before them, from the last put aside.
     * What's dragged is where it would be put; or last, unseen.
     * @param {Choice[]} rows
     */
    inOrder(rows) {
        if (!trying("sidebar")) return rows;
        const place = (/** @type {Choice} */ row) => this.order.indexOf(row.id ?? "");
        /** @type {Choice[]} */
        const sorted = rows.map(({group, ...row}) => row).sort((a, b) => place(a) - place(b));
        // Those that are gone, or on their way here, keep their places.
        this.order = [...sorted.flatMap((r) => r.id && place(r) < 0 ? [r.id] : []), ...this.order];
        const {dragging: d, landing} = this;
        if (!d) return sorted.map((r) => r.id === landing ? {...r, as: /** @type {const} */ ("held")} : r);
        const rest = sorted.filter((r) => r.id && r.id !== d.row.id);
        rest.splice(d.at ?? rest.length, 0, {...d.row, as: d.at === undefined ? "away" : "held"});
        return rest;
    }

    /** Its rows as they're drawn, by their ids. */
    get rows() {
        const els = /** @type {NodeListOf<HTMLElement>} */ (this.querySelectorAll(".choice[id]"));
        return new Map([...els].map((el, i) => [this.list.shown[i]?.id ?? "", el]));
    }

    willUpdate() {
        this.were = this.docked && !reducedMotion.matches ? new Map([...this.rows].map(([id, el]) => [id, el.getBoundingClientRect()])) : null;
        super.willUpdate();
    }

    /** They go to where they are now from where they were, as others come and go. */
    updated() {
        const {were} = this;
        if (!were?.size) return;
        for (const [id, el] of this.rows) {
            const [from, to] = [were.get(id), el.getBoundingClientRect()];
            for (const a of el.getAnimations()) if (a.id === "way") a.cancel();
            const by = from?.height ? from.top - el.getBoundingClientRect().top : 0;
            if (by && to.height) el.animate({translate: [`0 ${by}px`, "0 0"]}, {...WAY, id: "way"});
            else if (!from && to.height) el.animate({opacity: [0, 1]}, {...WAY, id: "way"});
        }
    }

    /** Has what's dragged at the place shown for it. */
    put() {
        const {dragging: d} = this;
        if (!d) return;
        const {id = ""} = d.row;
        const next = this.list.shown[this.list.shown.findIndex((r) => r.id === id) + 1]?.id;
        this.order = this.order.filter((i) => i !== id);
        this.order.splice(next ? this.order.indexOf(next) : this.order.length, 0, id);
        this.land();
    }

    /** What's dragged goes to its place, which is then where it is. */
    async land() {
        const {dragging: d, piece} = this;
        this.dragging = this.piece = null;
        this.landing = d?.row.id;
        this.requestUpdate();
        await this.updateComplete;
        const row = this.rows.get(d?.row.id ?? "");
        await piece?.land(row?.offsetHeight ? row : undefined);
        if (this.landing !== d?.row.id) return; // it's been taken again
        this.landing = undefined;
        this.requestUpdate();
    }

    /**
     * Shows where among the rows what's dragged over it would go; or not, once it isn't.
     * @param {{row: Choice, e: import("./drops.js").Pointer, held: {x: number, y: number}, from?: Element} | null} what
     *     from what shows it till then, if it's not from here
     */
    offer(what) {
        const d = this.dragging;
        if (!what) {
            if (!d) return;
            if (d.ours) d.at = undefined;
            else {
                this.dragging = null;
                this.piece?.remove();
                this.piece = null;
            }
            return this.requestUpdate();
        }
        const {row, e, held, from} = what;
        const list = /** @type {HTMLElement} */ (this.querySelector("[role=listbox]"));
        // By where they are to be, not on their way there.
        const y = e.clientY - list.getBoundingClientRect().top + list.scrollTop + list.offsetTop;
        const at = [...this.rows].filter(([id, el]) => id && id !== row.id && y > el.offsetTop + el.offsetHeight / 2).length;
        if (!d || d.at !== at) {
            this.dragging = {row, at, ours: d?.ours ?? false};
            this.requestUpdate();
        }
        if (!this.piece && from) {
            this.performUpdate(); // now: it's to be like its row
            const el = this.rows.get(row.id ?? "");
            if (el) this.piece = new Piece(el, held, lookOf(from));
        }
        this.piece?.be("row");
        this.piece?.move(e);
    }

    /** @param {Choice} row @param {PointerEvent} press */
    grab(row, press) {
        const {id = "", text} = row;
        delete row.as;
        this.dragged = false;
        if (!trying("sidebar") || press.button !== 0 || !id || this.places.shown.includes(id)) return; // another window has it: that's where a click goes
        const el = /** @type {HTMLElement} */ (press.currentTarget);
        const {left, top} = el.getBoundingClientRect();
        const held = {x: press.clientX - left, y: press.clientY - top};
        const what = {label: text, row};
        drag(press, {
            start: () => {
                this.dragged = true;
                this.landing = undefined;
                this.piece?.remove();
                this.piece = new Piece(el, held);
                this.dragging = {row, ours: true};
            },
            move: (e) => {
                const {piece} = this;
                if (!piece) return;
                const over = this.drops.over(what, e, held);
                if (over !== this) piece.be("tab");
                piece.move(e);
                piece.el.hidden = over?.localName === "rag-tabbar"; // it's a tab there
                piece.el.classList.toggle("nowhere", !over);
            },
            done: (_, dropped) => {
                const {piece} = this;
                if (dropped && piece && this.drops.taker) {
                    this.drops.drop({...what, from: piece.el});
                    this.offer(null);
                    this.dragging = null;
                    if (this.piece === piece) piece.remove();
                    this.piece = null;
                } else this.land(); // back
                this.drops.clear();
                if (super.open) this.hidePopover();
                this.requestUpdate();
            },
        });
    }

    /** Its edge is pressed. @param {PointerEvent} e */
    press(e) {
        if (e.button !== 0) return;
        const from = this.offsetWidth - e.clientX;
        drag(e, {move: (e) => this.resize(from + e.clientX), done() {}}, 0);
    }

    /** Its session goes from here to its tab, if it has one in this window. @param {Choice | undefined} choice */
    async choose(choice) {
        const el = this.docked && this.rows.get(choice?.id ?? "");
        if (!el) return super.choose(choice);
        const from = lookOf(el);
        await choice?.run?.();
        this.drops.page.land(choice?.id ?? "", from);
    }

    render() {
        if (!trying("sidebar")) return super.render();
        return html`<h2>${this.places.sessionsTitle}</h2>
            ${super.render()}
            <div class="edge" role="separator" aria-orientation="vertical" aria-label="Sidebar's edge"
                @pointerdown=${this.press} @dblclick=${() => this.resize(WIDTH.usual)}></div>`;
    }
}

customElements.define("rag-sessions", SessionsElement);
