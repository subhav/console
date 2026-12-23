/**
 * <rag-left>: what one may do next in a browser's tab whose console is done,
 * as the tab can't close itself: under what was done, whose last line says why.
 */
import {LitElement, html} from "lit";

export class LeftElement extends LitElement {
    /** @param {{text: string, run: () => void}[]} choices the likeliest first */
    constructor(choices) {
        super();
        this.choices = choices;
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    firstUpdated() {
        this.querySelector("button")?.focus();
    }

    render() {
        return this.choices.map(({text, run}) => html`<button type="button" @click=${run}>${text}</button>`);
    }
}

customElements.define("rag-left", LeftElement);
