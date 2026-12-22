/**
 * <rag-panel>: a panel docked at a side of a tab's console, or under it, for
 * what one looks at with it: files (file-panel.js), and the shell's
 * variables (variables.js), a tab each if there are several. It's dragged by
 * its header to another side, and by its edge to size it, or shut it. Where
 * it is, and its size there, hold for the next.
 */
import {LitElement, html, nothing} from "lit";
import {MenuElement} from "./menu.js";
import {icons, menuText, tip} from "./platform.js";
import {keepFocus} from "./toast.js";

/** @typedef {"left" | "right" | "bottom"} Side */

/** @type {Side[]} */
const SIDES = ["left", "bottom", "right"];
const SIDE = "panel-side";
/** Its size at a side: beside the console, its width; under it, its height. */
const SIZES = {
    left: {key: "panel-width", usual: 380, least: 200},
    right: {key: "panel-width", usual: 380, least: 200},
    bottom: {key: "panel-height", usual: 240, least: 100},
};
/** The least of the console it leaves; with no room for both, it's over it. */
const CONSOLE = {left: 260, right: 260, bottom: 100};
/** How far its header is pressed and moved, in px, before it drags. */
const DRAG = 6;

/**
 * What a panel shows.
 * @typedef {HTMLElement & {heading: string, description?: string}} Content
 */

export class PanelElement extends LitElement {
    /** @param {() => void} close it, with all that's in it */
    constructor(close) {
        super();
        this.close = close;
        /** @type {Content[]} */
        this.contents = [];
        this.body = document.createElement("div");
        this.body.className = "contents";
        /** @type {Content | undefined} the one in front */
        this.front = undefined;
        const side = /** @type {Side} */ (localStorage.getItem(SIDE));
        /** @type {Side} */
        this.side = SIDES.includes(side) ? side : "right";
        /** Its size, if there's room. */
        this.size = 0;
        this.role = "complementary";
        this.menu = new MenuElement(() => SIDES.map((side) => ({
            text: `Dock ${side === "bottom" ? "at the bottom" : side}`, checked: side === this.side, run: () => this.dock(side),
        })));
        this.addEventListener("keydown", (e) => {
            if (e.key !== "Escape" || e.defaultPrevented || !this.front) return;
            e.preventDefault();
            this.take(this.front);
        });
        this.fitted = new ResizeObserver(() => this.fit());
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    connectedCallback() {
        super.connectedCallback();
        this.dock(this.side);
        this.fitted.observe(/** @type {Element} */ (this.parentElement));
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        this.fitted.disconnect();
    }

    firstUpdated() {
        this.menu.under(/** @type {HTMLElement} */ (this.querySelector(".side")));
    }

    /** @param {Content} content in place of the same, if that's here */
    add(content) {
        const same = this.contents.find((c) => c.description === content.description && c.heading === content.heading);
        if (same) {
            this.contents.splice(this.contents.indexOf(same), 1, content);
            same.remove();
        } else this.contents.push(content);
        this.body.append(content);
        this.show(content);
    }

    /** @param {Content} content */
    show(content) {
        this.front = content;
        for (const c of this.contents) c.hidden = c !== content;
        this.requestUpdate();
    }

    /** Takes one out; with the last, the panel closes. @param {Content} content */
    take(content) {
        if (this.contents.length === 1) return this.close();
        const at = this.contents.indexOf(content);
        const focused = content.contains(document.activeElement);
        this.contents.splice(at, 1);
        content.remove();
        if (content !== this.front) return this.requestUpdate();
        const next = this.contents[Math.min(at, this.contents.length - 1)];
        this.show(next);
        if (focused) next.focus();
    }

    /** @param {Side} side */
    dock(side) {
        this.side = side;
        localStorage.setItem(SIDE, side);
        this.size = Number(localStorage.getItem(SIZES[side].key)) || SIZES[side].usual;
        for (const s of SIDES) this.parentElement?.classList.toggle(`dock-${s}`, s === side);
        this.fit();
        this.requestUpdate();
    }

    /** How much there is for it and the console. */
    get room() {
        const page = /** @type {HTMLElement} */ (this.parentElement);
        return this.side === "bottom" ? page.clientHeight : page.clientWidth;
    }

    /** Takes its size, or what the window has room for. */
    fit() {
        const {side, room} = this;
        if (!room) return; // not laid out
        const {least} = SIZES[side];
        const over = side !== "bottom" && room < least + CONSOLE[side];
        const shown = Math.round(Math.max(Math.min(least, room), Math.min(this.size, room - (over ? 40 : CONSOLE[side]))));
        this.classList.toggle("over", over);
        Object.assign(this.style, side === "bottom" ? {width: "", height: `${shown}px`} : {width: `${shown}px`, height: ""});
        this.shown = shown;
        this.requestUpdate();
    }

    /** @param {number} size */
    resize(size) {
        this.size = Math.max(SIZES[this.side].least, size);
        this.fit();
        this.size = this.shown ?? this.size;
        localStorage.setItem(SIZES[this.side].key, String(this.size));
    }

    /**
     * Its edge is pressed: it follows the pointer; past half the least it
     * can be, it closes when let go.
     * @param {PointerEvent} e
     */
    press(e) {
        if (e.button !== 0) return;
        const edge = /** @type {HTMLElement} */ (e.currentTarget);
        const at = (/** @type {PointerEvent} */ e) => ({left: e.clientX, right: -e.clientX, bottom: -e.clientY})[this.side];
        const from = (this.shown ?? 0) - at(e);
        e.preventDefault(); // selecting text, and taking the focus
        edge.setPointerCapture(e.pointerId);
        edge.onpointermove = (e) => {
            const size = from + at(e);
            this.classList.toggle("closing", size < SIZES[this.side].least / 2);
            this.resize(size);
        };
        edge.onpointerup = edge.onpointercancel = (e) => {
            edge.onpointermove = null;
            if (this.classList.contains("closing") && e.type === "pointerup") this.close();
            this.classList.remove("closing");
        };
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        const [more, less] = {left: ["ArrowRight", "ArrowLeft"], right: ["ArrowLeft", "ArrowRight"], bottom: ["ArrowUp", "ArrowDown"]}[this.side];
        if (e.key !== more && e.key !== less) return;
        e.preventDefault();
        this.resize((this.shown ?? 0) + (e.key === more ? 16 : -16));
    }

    /** Its header is pressed: dragged, it goes to the side it's let go at. @param {PointerEvent} e */
    pressHeader(e) {
        if (e.button !== 0 || /** @type {Element} */ (e.target).closest(".tool, rag-menu")) return;
        const header = /** @type {HTMLElement} */ (e.currentTarget);
        const page = /** @type {HTMLElement} */ (this.parentElement);
        const here = document.createElement("div");
        /** @type {Side | null} */
        let to = null;
        const move = (/** @type {PointerEvent} */ now) => {
            if (!to && Math.hypot(now.clientX - e.clientX, now.clientY - e.clientY) < DRAG) return;
            if (!to) {
                header.setPointerCapture(e.pointerId); // so it's no click, either
                page.append(here);
            }
            const {left, top, width, height} = page.getBoundingClientRect();
            const x = (now.clientX - left) / width;
            const y = (now.clientY - top) / height;
            to = 1 - y < Math.min(x, 1 - x) ? "bottom" : x < 0.5 ? "left" : "right";
            here.className = `dock-here ${to}`;
        };
        const done = (/** @type {Event} */ e) => {
            removeEventListener("pointermove", move);
            removeEventListener("pointerup", done);
            removeEventListener("pointercancel", done);
            here.remove();
            if (to && to !== this.side && e.type === "pointerup") this.dock(to);
        };
        addEventListener("pointermove", move);
        addEventListener("pointerup", done);
        addEventListener("pointercancel", done);
    }

    render() {
        const {contents, front, side} = this;
        if (!front) return nothing;
        this.ariaLabel = front.heading;
        const dockIcon = {left: icons.dockLeft, right: icons.dockRight, bottom: icons.dockBottom}[side];
        return html`
            <div class="edge" role="separator" aria-orientation=${side === "bottom" ? "horizontal" : "vertical"} aria-label="Panel's edge"
                aria-valuenow=${this.shown ?? 0} tabindex="0"
                @pointerdown=${this.press} @keydown=${this.key} @dblclick=${() => this.resize(SIZES[side].usual)}></div>
            <header @pointerdown=${this.pressHeader} @mousedown=${keepFocus}>
                ${contents.length === 1 ? html`<h2 title=${front.description ?? ""}>${front.heading}</h2>`
                    : html`<div class="shown" role="tablist" aria-label="In the panel">${contents.map((c) => html`<button type="button" role="tab" aria-selected=${String(c === front)}
                        title=${c.description ?? c.heading} @click=${() => this.show(c)} @auxclick=${(/** @type {MouseEvent} */ e) => e.button === 1 && this.take(c)}>${c.heading}</button>`)}</div>`}
                <button type="button" class="tool side" title=${tip("Dock side")} aria-label="Dock side" aria-haspopup="menu" .popoverTargetElement=${this.menu}>${dockIcon}</button>
                <button type="button" class="tool" title=${`${menuText("Close")} (Esc)`} aria-label="Close panel" @click=${() => this.take(front)}>${icons.close}</button>
                ${this.menu}
            </header>
            ${this.body}`;
    }
}

customElements.define("rag-panel", PanelElement);
