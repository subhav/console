/**
 * <rag-panel>: a panel beside a tab's console, for something to look at with
 * it: a file (file-panel.js), or the shell's variables (variables.js). Its
 * edge is dragged to size it, which holds for the next.
 */
import {LitElement, html} from "lit";
import {closeIcon} from "./icons.js";

const WIDTH = "panel-width";
/** The least wide it gets, and leaves the console. */
const LEAST = 200;

/**
 * What a panel shows.
 * @typedef {HTMLElement & {heading: string, description?: string}} Content
 */

export class PanelElement extends LitElement {
    /**
     * @param {Content} content
     * @param {() => void} close
     */
    constructor(content, close) {
        super();
        this.content = content;
        this.close = close;
        this.width = Number(localStorage.getItem(WIDTH)) || 380;
        this.role = "complementary";
        this.ariaLabel = content.heading;
        this.addEventListener("keydown", (e) => {
            if (e.key !== "Escape" || e.defaultPrevented) return;
            e.preventDefault();
            this.close();
        });
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    /** @param {number} width */
    resize(width) {
        const room = this.parentElement?.clientWidth ?? innerWidth;
        this.width = Math.round(Math.max(LEAST, Math.min(room - LEAST, width)));
        localStorage.setItem(WIDTH, String(this.width));
        this.requestUpdate();
    }

    /** @param {PointerEvent} e */
    press(e) {
        if (e.button !== 0) return;
        const edge = /** @type {HTMLElement} */ (e.currentTarget);
        const from = e.clientX + this.offsetWidth;
        e.preventDefault(); // selecting text, and taking the focus
        edge.setPointerCapture(e.pointerId);
        edge.onpointermove = (e) => this.resize(from - e.clientX);
        edge.onpointerup = edge.onpointercancel = () => (edge.onpointermove = null);
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
        e.preventDefault();
        this.resize(this.offsetWidth + (e.key === "ArrowLeft" ? 16 : -16));
    }

    render() {
        this.style.width = `${this.width}px`;
        return html`
            <div class="edge" role="separator" aria-orientation="vertical" aria-label="Panel's edge" aria-valuenow=${this.width} tabindex="0"
                @pointerdown=${this.press} @keydown=${this.key}></div>
            <header><h2 title=${this.content.description ?? ""}>${this.content.heading}</h2>
                <button type="button" class="tool" title="Close (Esc)" aria-label="Close panel" @click=${() => this.close()}>${closeIcon}</button></header>
            ${this.content}`;
    }
}

customElements.define("rag-panel", PanelElement);
