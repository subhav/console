/**
 * <rag-menu>: a menu: of a button, or where the user right-clicks. It's the
 * system's, if the window can show one of those (see MenuElement.system). If
 * not, it's drawn here as the platform draws them: the arrow keys move
 * through it, and a letter goes to the next item that starts with it.
 *
 * @typedef {object} MenuItem
 * @property {string} text
 * @property {string} [key] that does the same, as keymap.js has it, to show beside it
 * @property {boolean} [disabled]
 * @property {boolean} [checked] of a choice between a few, whether it's this
 * @property {() => void} run
 */
import {LitElement, html, nothing} from "lit";
import {menuKey} from "./keys.js";
import {menuText, platform} from "./platform.js";

export class MenuElement extends LitElement {
    /**
     * Shows a menu of the system's, if the window can.
     * @type {import("./window.js").ConsoleWindow["popup"]}
     */
    static system = undefined;

    /** @param {() => (MenuItem | null)[]} items as it opens; null: a line between groups */
    constructor(items) {
        super();
        this.items = items;
        /** @type {(MenuItem | null)[]} */
        this.shown = [];
        /** @type {HTMLElement | undefined} whose menu it is */
        this.button = undefined;
        this.popover = "auto"; // on top, until Esc, or a click elsewhere
        this.addEventListener("beforetoggle", (e) => {
            if (/** @type {ToggleEvent} */ (e).newState !== "open") return;
            this.shown = this.items();
            if (MenuElement.system && this.button) {
                e.preventDefault();
                MenuElement.system(this.shown, this.button.getBoundingClientRect());
            } else this.requestUpdate();
        });
        this.addEventListener("keydown", (e) => this.key(e));
        this.addEventListener("contextmenu", (e) => e.preventDefault());
        this.tabIndex = -1;
        this.autofocus = true; // as it opens
        this.role = "menu";
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    /**
     * The menu of a button: under it, its right edge at the button's; or, if
     * the platform's have an arrow, with that at the button's middle. The
     * button opens and closes it, as its popovertarget.
     * @param {HTMLElement} button
     */
    under(button) {
        this.button = button;
        this.classList.add("under");
        this.addEventListener("beforetoggle", async (e) => {
            if (e.defaultPrevented) return;
            const {bottom, left, right} = button.getBoundingClientRect();
            const middle = innerWidth - (left + right) / 2; // from the right, as all here
            const place = (/** @type {number} */ top, /** @type {number} */ from) => Object.assign(this.style, {top: `${bottom + top}px`, right: `${from}px`, left: "auto"});
            if (!platform.menuArrow) return place(2, innerWidth - right);
            await this.updateComplete;
            await new Promise(requestAnimationFrame); // it's laid out, and not yet seen
            const width = this.offsetWidth;
            const from = Math.max(6, Math.min(innerWidth - width - 6, middle - width / 2));
            place(12, from);
            this.style.setProperty("--arrow", `${middle - from}px`);
        });
    }

    /**
     * Opens where the user right-clicked, in the window.
     * @param {number} x
     * @param {number} y
     */
    async showAt(x, y) {
        if (MenuElement.system) return MenuElement.system(this.items(), new DOMRect(x, y));
        this.hidePopover();
        Object.assign(this.style, {left: `${x}px`, top: `${y}px`, right: "auto"});
        this.showPopover();
        await this.updateComplete;
        const {width, height} = this.getBoundingClientRect();
        this.style.left = `${Math.max(0, Math.min(x, innerWidth - width - 4))}px`;
        this.style.top = `${y + height + 4 > innerHeight ? Math.max(0, y - height) : y}px`;
    }

    /** @param {MenuItem} item */
    choose(item) {
        if (item.disabled) return;
        this.hidePopover(); // and the focus goes back to where it was
        item.run();
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        const all = /** @type {HTMLElement[]} */ ([...this.querySelectorAll(".item:not([aria-disabled=true])")]);
        const at = all.indexOf(/** @type {HTMLElement} */ (document.activeElement));
        const n = all.length;
        if (e.ctrlKey || e.altKey || e.metaKey) return;
        if (e.key === "ArrowDown") all[(at + 1) % n]?.focus();
        else if (e.key === "ArrowUp") all[at < 0 ? n - 1 : (at + n - 1) % n]?.focus();
        else if (e.key === "Home") all[0]?.focus();
        else if (e.key === "End") all[n - 1]?.focus();
        else if (e.key === "Enter" || e.key === " ") all[at]?.click();
        else if (e.key === "Tab") this.hidePopover();
        else if (e.key.length === 1) {
            const letter = e.key.toLowerCase();
            [...all.slice(at + 1), ...all.slice(0, at + 1)].find((el) => el.textContent?.trim().toLowerCase().startsWith(letter))?.focus();
        } else return;
        e.preventDefault();
        e.stopPropagation();
    }

    render() {
        return this.shown.map((item) => item
            ? html`<div class="item" role=${item.checked === undefined ? "menuitem" : "menuitemradio"} tabindex="-1"
                aria-disabled=${String(Boolean(item.disabled))} aria-checked=${item.checked === undefined ? nothing : String(item.checked)}
                @click=${() => this.choose(item)}
                @pointermove=${(/** @type {PointerEvent} */ e) => item.disabled || /** @type {HTMLElement} */ (e.currentTarget).focus()}
                @pointerleave=${() => this.focus()}
                ><span class="text">${menuText(item.text)}</span>${item.key ? html`<span class="key">${menuKey(item.key)}</span>` : nothing}</div>`
            : html`<div class="line" role="separator"></div>`);
    }
}

customElements.define("rag-menu", MenuElement);
