/**
 * <rag-picker>: a palette: a list to choose from, over the top of the
 * window, with a box that narrows it. As in VS Code or Windows Terminal, the
 * focus stays in the box, and the arrow keys move through the list; to a
 * screen reader it's a combobox, open. A short list needs no box: it's under
 * the button that opens it, and has the focus itself.
 *
 * @typedef {object} Choice
 * @property {string} text
 * @property {string} [detail] more about it, beside it
 * @property {string} [under] and under it
 * @property {"busy" | "idle"} [icon] of a session, as its tab would have
 * @property {string} [group] the heading it's under, with those beside it
 * @property {string} [id] what tells it from others with the same text
 * @property {string} [action] what choosing it does, if that's not plain:
 *     said while it's selected
 * @property {() => void} [run] what choosing it does; without one, it only
 *     says something, such as that more are on the way
 * @property {{name: string, run: () => void}} [close] ends what it's of, by a
 *     button at its end, as a tab has, or the Delete key; the list stays
 */
import {LitElement, html, nothing} from "lit";
import {ring, symbol} from "./icons.js";

export class PickerElement extends LitElement {
    /**
     * @param {string} label what's chosen, and typed
     * @param {(typed: string) => Choice[]} choices all there are, those of a
     *     group together; typed is what's in the box, for a choice made of it
     * @param {{box?: boolean, none?: string}} [as] whether it has a box; and what it says with nothing to list
     */
    constructor(label, choices, {box = true, none = "Nothing matches"} = {}) {
        super();
        this.label = label;
        this.choices = choices;
        this.box = box;
        this.none = none;
        this.typed = "";
        /** @type {Choice[]} those in the list, in order */
        this.shown = [];
        /** Which of them is selected, or -1. */
        this.at = -1;
        this.popover = "auto"; // on top, until Esc, or a click elsewhere
        /** Whether it's to list them: closed, it holds on to none, as each may hold a tab that has gone. */
        this.listing = false;
        this.addEventListener("beforetoggle", (e) => {
            this.listing = /** @type {ToggleEvent} */ (e).newState === "open";
            this.typed = "";
            this.at = -1;
            if (this.input) this.input.value = "";
            this.requestUpdate();
        });
        this.addEventListener("keydown", (e) => this.key(e));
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
        if (e.key === "Enter") this.choose(this.shown[this.at]);
        else if (e.key === "Delete" && !this.box) this.shown[this.at]?.close?.run();
        else if (e.key === "ArrowDown") this.move(1);
        else if (e.key === "ArrowUp") this.move(-1);
        else return;
        e.preventDefault();
    }

    /** @param {number} by */
    move(by) {
        this.at = nextChoice(this.shown, this.at, by);
        this.requestUpdate();
    }

    /** @param {Choice | undefined} choice */
    choose(choice) {
        if (!choice?.run) return;
        this.hidePopover();
        choice.run();
    }

    /** Lists those that match what's typed: each word of it, anywhere. */
    willUpdate() {
        const was = this.shown[this.at];
        this.shown = this.listing ? matching(this.choices(this.typed), this.typed) : [];
        // The one selected stays so as others come; else the first is.
        const same = this.shown.findIndex((c) => c.run && was && sameChoice(c, was));
        this.at = same < 0 ? this.shown.findIndex((c) => c.run) : same;
    }

    updated() {
        this.querySelector("[aria-selected=true]")?.scrollIntoView({block: "nearest"});
    }

    render() {
        // Whichever is first has the focus, as it opens.
        const active = this.at < 0 ? nothing : `choice-${this.at}`;
        return html`
            ${this.box ? html`<input type="text" role="combobox" aria-expanded="true" aria-controls="choices" aria-activedescendant=${active}
                aria-label=${this.label} placeholder=${this.label} autocomplete="off" spellcheck="false" autofocus
                @input=${(/** @type {InputEvent} */ e) => {
                    this.typed = /** @type {HTMLInputElement} */ (e.target).value.trim();
                    this.at = -1;
                    this.requestUpdate();
                }}>` : nothing}
            <div id=${this.box ? "choices" : nothing} role="listbox" aria-label=${this.label} tabindex="-1" ?autofocus=${!this.box} aria-activedescendant=${this.box ? nothing : active} @mousedown=${(/** @type {Event} */ e) => e.preventDefault()}>
                ${choiceRows(this.shown, this.at, "choice", (c) => this.choose(c))}
                ${this.shown.length ? nothing : html`<div class="choice" role="option" aria-disabled="true">${this.none}</div>`}
            </div>`;
    }
}

/** Whether two are one, listed again: a session's folder may have changed since. @param {Choice} a @param {Choice} b */
export function sameChoice(a, b) {
    return a.group === b.group && a.id === b.id && (Boolean(a.id) || a.text === b.text);
}

/**
 * The next that can be chosen, or the one before; past the end, from the other.
 * @param {Choice[]} choices
 * @param {number} at the one selected, or -1
 * @param {number} by 1 or -1
 */
export function nextChoice(choices, at, by) {
    const n = choices.length;
    let next = at < 0 && by < 0 ? 0 : at;
    for (let k = 0; k < n; k++) {
        next = (next + by + n) % n;
        if (choices[next].run) return next;
    }
    return at;
}

/**
 * A list's rows, under the headings of their groups.
 * @param {Choice[]} choices
 * @param {number} at the one selected, or -1
 * @param {string} id what the rows' ids start with
 * @param {(c: Choice) => void} choose
 */
export function choiceRows(choices, at, id, choose) {
    return choices.map((c, i) => html`
        ${c.group && c.group !== choices[i - 1]?.group ? html`<div class="group" role="presentation">${c.group}</div>` : nothing}
        <div class="choice" role="option" id=${`${id}-${i}`} aria-selected=${String(i === at)} aria-disabled=${String(!c.run)}
            @click=${() => choose(c)}>${choiceParts(c)}</div>`);
}

/** @param {Choice} c */
function choiceParts(c) {
    return html`${c.icon ? html`<span class="icon">${c.icon === "busy" ? ring : symbol("console")}</span>` : nothing}<span class="text">${c.text}${
        c.under ? html`<span class="under">${c.under}</span>` : nothing}</span>${c.detail ? html`<span class="detail">${c.detail}</span>` : nothing}${
        c.action ? html`<span class="action">${c.action}</span>` : nothing}${
        c.close ? html`<button type="button" class="close" tabindex="-1" title=${c.close.name} aria-label=${c.close.name} @click=${(/** @type {Event} */ e) => {
            e.stopPropagation();
            c.close?.run();
        }}>${symbol("close")}</button>` : nothing}`;
}

/** Those that match what's typed. @param {Choice[]} choices @param {string} typed */
export function matching(choices, typed) {
    return choices.filter((c) => hasWords(`${c.text} ${c.detail ?? ""}`, typed));
}

/** Whether a text has each word typed, anywhere. @param {string} text @param {string} typed */
export function hasWords(text, typed) {
    text = text.toLowerCase();
    return typed.toLowerCase().split(/\s+/).every((w) => text.includes(w));
}

customElements.define("rag-picker", PickerElement);
