/**
 * The sessions button's list: the host's sessions that aren't in this window,
 * what the user has put aside, or has elsewhere. It's a menu; or, as an
 * experiment, the window's sidebar: it slides out from the side, and pushes
 * the console over; or in a narrow window, slides out over it, till a click
 * elsewhere. It's the same list from the same place, and the button that opens
 * it stays where it is, to close it.
 *
 * A row in it can be dragged to where the session is to be (drops.js), as a
 * tab can be to a place among the rows. Nothing in it moves by itself: each
 * stays where the user put it, or saw it last.
 */
import {html} from "lit";
import {drag} from "./drag.js";
import {PickerElement} from "./picker.js";
import {trying} from "./settings-file.js";

const WIDTH = {key: "sidebar-width", usual: 264, least: 180, most: 480};
const OPEN = "sidebar";
/** How it slides out, and back: --slide-out, in window.css, too. */
const SLIDE = {duration: 280, easing: "cubic-bezier(0.1, 0.75, 0.2, 1)"};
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
        /** @type {number | undefined} which of them a tab dragged over it would go before */
        this.at = undefined;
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
        return trying("layout") && roomy.matches;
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
        if (trying("layout")) this.classList.add("over");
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
        const moves = trying("layout") && !reducedMotion.matches && this.places.others !== null;
        if (super.open) this.hidePopover();
        this.docked = on;
        root.classList.toggle("docked", on);
        const slide = (/** @type {string[]} */ translate) => Promise.allSettled(this.beside().map((el) => el.animate({translate}, SLIDE).finished));
        if (on) {
            this.removeAttribute("popover");
            this.listing = true;
            this.list.forget();
            this.classList.remove("under", "over");
            this.classList.add("docked");
            this.removeAttribute("style");
            const laid = () => root.classList.toggle("with-sidebar", this.docked);
            // It's where it'll be, with the rest over it, still as wide.
            if (moves) slide(["0", `${this.width}px`]).then(laid);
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
            if (moves) slide([`${this.width}px`, "0"]).then(folded);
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
     * @param {import("./choices.js").Choice[]} rows
     */
    inOrder(rows) {
        if (!trying("layout")) return rows;
        const place = (/** @type {import("./choices.js").Choice} */ row) => this.order.indexOf(row.id ?? "");
        const sorted = rows.map(({group, ...row}) => row).sort((a, b) => place(a) - place(b));
        // Those that are gone, or on their way here, keep their places.
        this.order = [...sorted.flatMap((r) => r.id && place(r) < 0 ? [r.id] : []), ...this.order];
        return sorted;
    }

    /** Has a session at the place shown for it. @param {string} id */
    put(id) {
        const before = this.list.shown.filter((r) => r.id !== id)[this.at ?? Infinity]?.id;
        this.order = this.order.filter((i) => i !== id);
        this.order.splice(before ? this.order.indexOf(before) : this.order.length, 0, id);
        this.requestUpdate();
    }

    /**
     * Shows where among the rows what's dragged over it would go; or not, once it isn't.
     * @param {number | null} y
     * @param {string} [id] if it's of those here
     */
    offer(y, id) {
        const rows = /** @type {HTMLElement[]} */ ([...this.querySelectorAll(".choice[id]:not(.held)")]);
        const others = rows.filter((_, i) => this.list.shown[i].id !== id);
        this.at = y === null ? undefined : others.filter((el) => {
            const box = el.getBoundingClientRect();
            return y > box.top + box.height / 2;
        }).length;
        rows.forEach((el) => el.classList.toggle("after", others[this.at ?? -1] === el));
        this.classList.toggle("last", this.at === others.length);
    }

    /** @param {import("./choices.js").Choice} row @param {PointerEvent} press */
    grab(row, press) {
        const {id = "", text} = row;
        this.dragged = false;
        if (!trying("layout") || press.button !== 0 || !id || this.places.shown.includes(id)) return; // another window has it: that's where a click goes
        const el = /** @type {HTMLElement} */ (press.currentTarget);
        const {left, top, width} = el.getBoundingClientRect();
        const held = {x: press.clientX - left, y: press.clientY - top};
        const from = {label: text, id};
        /** @type {HTMLElement} */
        let copy;
        drag(press, {
            start: () => {
                this.dragged = true;
                copy = /** @type {HTMLElement} */ (el.cloneNode(true));
                copy.classList.add("held");
                copy.style.width = `${width}px`;
                this.append(copy);
                el.classList.add("lifted");
            },
            move: (e) => {
                const over = this.drops.over(from, e, held);
                copy.style.translate = `${e.clientX - held.x}px ${e.clientY - held.y}px`;
                copy.hidden = over?.localName === "rag-tabs"; // it's a tab there
            },
            done: (_, dropped) => {
                copy.remove();
                if (super.open) this.hidePopover();
                el.classList.remove("lifted");
                if (dropped) this.drops.drop(from);
                this.drops.clear();
            },
        });
    }

    /** Its edge is pressed. @param {PointerEvent} e */
    press(e) {
        if (e.button !== 0) return;
        const from = this.offsetWidth - e.clientX;
        drag(e, {move: (e) => this.resize(from + e.clientX), done() {}}, 0);
    }

    /** @param {import("./choices.js").Choice | undefined} choice */
    choose(choice) {
        if (!this.docked) super.choose(choice);
        else choice?.run?.();
    }

    render() {
        if (!trying("layout")) return super.render();
        return html`<h2>Not in this window</h2>
            ${super.render()}
            <div class="edge" role="separator" aria-orientation="vertical" aria-label="Sidebar's edge"
                @pointerdown=${this.press} @dblclick=${() => this.resize(WIDTH.usual)}></div>`;
    }
}

customElements.define("rag-sessions", SessionsElement);
