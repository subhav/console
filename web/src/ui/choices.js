/**
 * A list to choose from: the palette's (picker.js), or the address's (navbar.js).
 * The arrow keys move through it, while the focus stays in the box it's of.
 *
 * @typedef {object} Choice
 * @property {string} text
 * @property {string} [detail] more about it, beside it
 * @property {string} [under] and under it
 * @property {"console" | "agent"} [icon] what it is, if a list has several kinds
 * @property {import("./tab-strip.js").TabLike["state"]} [state] what's going on in it, as a tab would show it
 * @property {string} [group] the heading it's under, with those beside it
 * @property {string} [marks] words in what's under it to have stand out
 * @property {string} [id] what tells it from others with the same text
 * @property {string} [action] what choosing it does, if that's not plain:
 *     said while it's selected
 * @property {string} [opens] where: "new tab"; or "" for here
 * @property {boolean} [named] its text is a name, and its detail the address
 * @property {{name: string, color: string}} [hue] a name that has a color, as sheets know it, where its text or detail is that, or begins with it and a colon
 * @property {{name: string, run: () => void}} [star] saves it, by a button at its end
 * @property {() => void} [run] what choosing it does; without one, it only
 *     says something, such as that more are on the way
 * @property {{name: string, run: () => void}} [close] ends what it's of, or has it listed no more, by a
 *     button at its end, as a tab has, or the Delete key, or with a box to type in, Shift-Delete; the list stays
 * @property {"held" | "away"} [as] it's being dragged: here, where there's an
 *     empty place for it, or elsewhere, and there's none
 */
import {html, nothing} from "lit";
import {ring, symbol} from "./icons.js";

/** @template {Choice} [C=Choice] what its rows are, if that's more */
export class ChoiceList {
    /** @type {C[]} all it has, in order */
    shown = [];
    /** Which of them is selected, or -1. */
    at = -1;
    /** Whether the user selected it. */
    moved = false;
    /** @type {((c: C, press: PointerEvent) => void) | undefined} what pressing one does, if they can be dragged */
    grab = undefined;

    /**
     * @param {import("lit").LitElement} host whose list it is, which draws it
     * @param {string} id what the rows' ids start with
     * @param {(c: C) => void} choose
     */
    constructor(host, id, choose) {
        this.host = host;
        this.id = id;
        this.choose = choose;
        host.addController(this);
    }

    hostUpdated() {
        this.host.querySelector(".choice[aria-selected=true]")?.scrollIntoView({block: "nearest"});
    }

    /**
     * Lists these. The one selected stays so as others come, or if it's gone, the
     * one that's there now; without one, it's the first.
     * @param {C[]} choices
     * @param {boolean} [first] whether one is, till the user selects it
     */
    list(choices, first = true) {
        const was = this.shown[this.at], last = Math.min(this.at, choices.length - 1);
        this.shown = choices;
        this.at = choices.findIndex((c) => c.run && was && sameChoice(c, was));
        if (this.at < 0 && this.moved && choices[last]?.run) this.at = last;
        if (this.at >= 0) return;
        this.moved = false;
        if (first) this.at = choices.findIndex((c) => c.run);
    }

    /** Forgets which is selected: what it was chosen for has changed. */
    forget() {
        this.at = -1;
        this.moved = false;
    }

    get selected() {
        return /** @type {C | undefined} */ (this.shown[this.at]);
    }

    /** Selects the next that can be chosen, or the one before; past the end, from the other. @param {1 | -1} by */
    move(by) {
        const n = this.shown.length;
        const from = this.at < 0 && by < 0 ? 0 : this.at;
        const next = this.shown.map((_, k) => (from + by * (k + 1) + n * 2) % n).find((i) => this.shown[i].run);
        if (next === undefined) return;
        this.at = next;
        this.moved = true;
        this.host.requestUpdate();
    }

    /** The id of the row selected, for whose list it is to screen readers. */
    get active() {
        return this.at < 0 ? nothing : `${this.id}-${this.at}`;
    }

    /** Its rows, under the headings of their groups. */
    rows() {
        return this.shown.map((c, i) => html`
            ${c.group && c.group !== this.shown[i - 1]?.group ? html`<div class="group" role="presentation">${c.group}</div>` : nothing}
            <div class=${["choice", c.as, c.named && "named"].filter(Boolean).join(" ")} role="option" id=${`${this.id}-${i}`} aria-selected=${String(i === this.at)} aria-disabled=${String(!c.run)}
                @pointerdown=${(/** @type {PointerEvent} */ e) => this.grab?.(c, e)} @click=${() => this.choose(c)}>${parts(c)}</div>`);
    }
}

/** @param {Choice} c */
function parts(c) {
    return html`${c.icon ? html`<span class="icon state ${c.state ?? ""}">${c.state === "busy" ? ring : symbol(c.icon)}</span>` : nothing}<span class="text">${marked(c.text, c)}${
        c.under ? html`<span class="under">${c.marks ? bold(c.under, c.marks) : c.under}</span>` : nothing}</span>${c.detail ? html`<span class="detail">${marked(c.detail, c)}</span>` : nothing}${
        c.opens ? html`<span class="opens">${c.opens}</span>` : nothing}${
        c.action ? html`<span class="action">${c.action}</span>` : nothing}${
        c.star ? endButton("star", c.star) : nothing}${
        c.close ? endButton("close", c.close) : nothing}`;
}

/** A text with some words in it made bold. @param {string} text @param {string} words */
function bold(text, words) {
    const any = words.trim().split(/\s+/).map((w) => w.replace(/[\\^$.*+?()[\]{}|]/g, "\\$&")).join("|");
    return text.split(new RegExp(`(${any})`, "gi")).map((part, i) => i % 2 ? html`<b>${part}</b>` : part);
}

/** @param {"star" | "close"} kind @param {{name: string, run: () => void}} does */
const endButton = (kind, {name, run}) => html`<button type="button" class=${kind} tabindex="-1" title=${name} aria-label=${name} @click=${(/** @type {Event} */ e) => {
    e.stopPropagation();
    run();
}}>${symbol(kind)}</button>`;

/** A text, with a name it begins with in the color that has. @param {string} text @param {Choice} c */
function marked(text, {hue}) {
    if (!hue || !`${text}:`.startsWith(`${hue.name}:`)) return text;
    return html`<span class="hue" data-hue=${hue.color}>${hue.name}</span>${text.slice(hue.name.length)}`;
}

/** Whether two are one, listed again: what it says may have changed since. @param {Choice} a @param {Choice} b */
function sameChoice(a, b) {
    return a.group === b.group && a.id === b.id && (Boolean(a.id) || a.text === b.text);
}

/**
 * Those that match what's typed: each word of it, anywhere.
 * @template {Choice} C
 * @param {C[]} choices
 * @param {string} typed
 */
export function matching(choices, typed) {
    return choices.filter((c) => hasWords(`${c.text} ${c.detail ?? ""}`, typed));
}

/** Whether a text has each word typed, anywhere. @param {string} text @param {string} typed */
export function hasWords(text, typed) {
    text = text.toLowerCase();
    return typed.toLowerCase().split(/\s+/).every((w) => text.includes(w));
}
