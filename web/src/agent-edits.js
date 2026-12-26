/**
 * <rag-edits>: what an agent changed for a question, to read beside the
 * conversation: each file, with its changes in the order they were made.
 */
import {LitElement, html} from "lit";

/** @typedef {import("./agent-work.js").Edited} Edited */

/** @param {import("./diff.js").DiffLine[]} lines */
export const drawDiff = (lines) => html`<div class="diff">${lines.map((l) => html`<div class=${l.is}>${l.text}</div>`)}</div>`;

/** How many lines were added, and removed. @param {{added: number, removed: number}} of */
export const drawCounts = ({added, removed}) => html`<span class="counts"><span class="plus">+${added}</span> <span class="minus">−${removed}</span></span>`;

export class EditsElement extends LitElement {
    heading = "Changes";

    /** @param {Edited[]} files @param {(path: string) => string} short a path, as it's shown */
    constructor(files, short) {
        super();
        this.files = files;
        this.short = short;
        this.tabIndex = -1;
    }

    createRenderRoot() {
        return this;
    }

    /** @param {string} path */
    async show(path) {
        await this.updateComplete;
        this.children[this.files.findIndex((f) => f.path === path)]?.scrollIntoView();
    }

    render() {
        return this.files.map((f) => html`<section aria-label=${this.short(f.path)}>
            <h3 title=${f.path}><span>${this.short(f.path)}</span>${drawCounts(f)}</h3>
            ${f.changes.map(drawDiff)}
        </section>`);
    }
}

customElements.define("rag-edits", EditsElement);
