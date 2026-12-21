/**
 * <rag-picker>: a list to choose from, over the status bar, with a box that
 * narrows it. It's the browser's own controls, a popover with a text box
 * and a list box, so it looks and works as they do: css only places it.
 *
 * @typedef {object} Choice
 * @property {string} text
 * @property {string} [group] the heading it's under, with those beside it
 * @property {() => void} [run] what choosing it does; without one, it only
 *     says something, such as that more are on the way
 */
import {LitElement, html, nothing} from "lit";

/** The most rows it shows, before it scrolls. */
const ROWS = 14;

export class PickerElement extends LitElement {
    /**
     * @param {string} label what's chosen, and typed
     * @param {(typed: string) => Choice[]} choices all there are; typed is
     *     what's in the box, for a choice made of it, which is kept
     *     whatever it says
     */
    constructor(label, choices) {
        super();
        this.label = label;
        this.choices = choices;
        this.typed = "";
        /** @type {Choice[]} those in the list, in order */
        this.shown = [];
        /** What was selected, for typed as it was: see updated. */
        this.was = /** @type {string | undefined} */ (undefined);
        this.wasTyped = "";
        this.popover = "auto";
        this.addEventListener("keydown", this.key);
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    get input() {
        return /** @type {HTMLInputElement} */ (this.querySelector("input"));
    }

    get list() {
        return /** @type {HTMLSelectElement} */ (this.querySelector("select"));
    }

    get open() {
        return this.matches(":popover-open");
    }

    async show() {
        this.typed = "";
        this.requestUpdate();
        await this.updateComplete;
        this.input.value = "";
        this.list.selectedIndex = this.first();
        this.showPopover();
        this.input.focus();
    }

    /** Those that match what's typed: each word of it, anywhere. */
    matching() {
        const words = this.typed.toLowerCase().split(/\s+/);
        return this.choices(this.typed).filter((c) => words.every((w) => c.text.toLowerCase().includes(w)));
    }

    /** The first that can be chosen, or -1. */
    first() {
        return [...this.list.options].findIndex((o) => !o.disabled);
    }

    /** @param {KeyboardEvent} e */
    key = (e) => {
        if (e.isComposing) return;
        if (e.key === "Enter") {
            e.preventDefault();
            this.choose();
        } else if (e.target === this.input && ["ArrowUp", "ArrowDown"].includes(e.key)) {
            e.preventDefault();
            const {options, selectedIndex} = this.list;
            const step = e.key === "ArrowUp" ? -1 : 1;
            let i = selectedIndex + step;
            while (options[i]?.disabled) i += step;
            if (options[i]) this.list.selectedIndex = i;
        }
    };

    choose() {
        const run = this.shown[this.list.selectedIndex]?.run;
        if (!run) return;
        this.hidePopover();
        run();
    }

    /** What's selected stays so as the list changes, or else the first is. */
    updated() {
        const same = this.shown.findIndex((c) => c.run && c.text === this.was);
        this.list.selectedIndex = same < 0 ? this.first() : same;
    }

    render() {
        this.was = this.typed === this.wasTyped ? this.list?.selectedOptions[0]?.text : undefined;
        this.wasTyped = this.typed;
        this.shown = this.matching();
        /** @type {Map<string, Choice[]>} */
        const groups = new Map();
        for (const c of this.shown) groups.set(c.group ?? "", [...(groups.get(c.group ?? "") ?? []), c]);
        const options = (/** @type {Choice[]} */ list) => list.map((c) => html`<option ?disabled=${!c.run}>${c.text}</option>`);
        const rows = this.shown.length + [...groups.keys()].filter(Boolean).length;
        return html`
            <input type="text" aria-label=${this.label} placeholder=${this.label} autocomplete="off" spellcheck="false"
                @input=${() => {
                    this.typed = this.input.value.trim();
                    this.requestUpdate();
                }}>
            <select aria-label=${this.label} size=${Math.max(2, Math.min(ROWS, rows))}
                @click=${(/** @type {MouseEvent} */ e) => e.target instanceof HTMLOptionElement && this.choose()}>
                ${[...groups].map(([name, list]) => (name ? html`<optgroup label=${name}>${options(list)}</optgroup>` : options(list)))}
                ${this.shown.length ? nothing : html`<option disabled>Nothing matches</option>`}
            </select>`;
    }
}

customElements.define("rag-picker", PickerElement);
