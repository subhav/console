/**
 * <rag-picker>: a palette: a list to choose from (choices.js), over the top of
 * the window, with a box that narrows it, as in VS Code or Windows Terminal; to a
 * screen reader it's a combobox, open. A short list needs no box: it's under
 * the button that opens it, and has the focus itself.
 *
 * @typedef {import("./choices.js").Choice} Choice
 */
import {LitElement, html, nothing} from "lit";
import {keepFocus} from "./buttons.js";
import {ChoiceList, matching} from "./choices.js";
import {gone} from "./floats.js";

export class PickerElement extends LitElement {
    /**
     * @param {string} label what's chosen, and typed
     * @param {(typed: string) => Choice[]} choices all there are, those of a
     *     group together; typed is what's in the box, for a choice made of it
     * @param {{box?: boolean, none?: string}} [as] whether it has a box; and what it says with nothing to list
     */
    constructor(label, choices, {box = true, none = "No results"} = {}) {
        super();
        this.label = label;
        this.choices = choices;
        this.box = box;
        this.none = none;
        this.typed = "";
        this.classList.add("picker"); // what it's drawn as, whichever list it is
        this.list = new ChoiceList(this, "choice", (c) => this.choose(c));
        this.popover = "auto"; // on top, until Esc, or a click elsewhere
        /** Whether it's to list them: closed, it holds on to none, as each may hold a tab that has gone. */
        this.listing = false;
        this.addEventListener("toggle", async () => {
            await gone(this);
            if (this.open) return;
            this.listing = false;
            this.requestUpdate();
        });
        this.addEventListener("beforetoggle", (e) => {
            if (/** @type {ToggleEvent} */ (e).newState !== "open") return;
            this.listing = true;
            this.typed = "";
            this.list.forget();
            if (this.input) this.input.value = "";
            this.requestUpdate();
        });
        this.addEventListener("keydown", (e) => this.key(e));
        this.addEventListener("mousedown", keepFocus);
    }

    createRenderRoot() {
        return this;
    }

    get input() {
        return this.querySelector("input");
    }

    get open() {
        return this.matches(":popover-open");
    }

    /** Whether one is selected from the start, for Enter. */
    get picks() {
        return true;
    }

    /**
     * Has it open under a button, whose popovertarget it is: from its left,
     * or in the right half of the window, to its right.
     * @param {HTMLElement} button
     */
    under(button) {
        const {left, right, bottom, width} = button.getBoundingClientRect();
        const {clientWidth} = document.documentElement;
        this.classList.add("under");
        Object.assign(this.style, {top: `${bottom}px`}, left < clientWidth / 2
            ? {left: `${left}px`, right: "auto", transformOrigin: `${width / 2}px 0`}
            : {left: "auto", right: `${clientWidth - right}px`, transformOrigin: `calc(100% - ${width / 2}px) 0`});
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.isComposing) return;
        if (e.key === "Enter") this.choose(this.list.selected);
        else if (e.key === "Delete" && !this.box) this.list.selected?.close?.run();
        else if (e.key === "ArrowDown") this.list.move(1);
        else if (e.key === "ArrowUp") this.list.move(-1);
        else return;
        e.preventDefault();
    }

    /** @param {Choice | undefined} choice */
    choose(choice) {
        if (!choice?.run) return;
        this.hidePopover();
        choice.run();
    }

    willUpdate() {
        this.list.list(this.listing ? matching(this.choices(this.typed), this.typed) : [], this.picks);
    }

    render() {
        // Whichever is first has the focus, as it opens.
        const {active, shown} = this.list;
        return html`
            ${this.box ? html`<input type="text" role="combobox" aria-expanded="true" aria-controls="choices" aria-activedescendant=${active}
                aria-label=${this.label} placeholder=${this.label} autocomplete="off" spellcheck="false" autofocus
                @input=${(/** @type {InputEvent} */ e) => {
                    this.typed = /** @type {HTMLInputElement} */ (e.target).value.trim();
                    this.list.forget();
                    this.requestUpdate();
                }}>` : nothing}
            <div id=${this.box ? "choices" : nothing} role="listbox" aria-label=${this.label} tabindex="-1" ?autofocus=${!this.box} aria-activedescendant=${this.box ? nothing : active}>
                ${this.list.rows()}
                ${shown.length ? nothing : html`<div class="choice" role="option" aria-disabled="true">${this.none}</div>`}
            </div>`;
    }
}

customElements.define("rag-picker", PickerElement);
