/**
 * <rag-toast>: a note, over the bottom of the window, for a moment:
 * feedback for an action with nothing else to show for it ("Copied"),
 * perhaps with a button to undo it.
 */
import {LitElement, html, nothing} from "lit";
import {keepFocus} from "./buttons.js";

/** How long a note shows; and one with a button, which takes longer to reach. */
const NOTE_MS = 2500;
const ACTION_MS = 8000;

export class ToastElement extends LitElement {
    constructor() {
        super();
        this.classList.add("float");
        this.text = "";
        /** @type {{text: string, run: () => void} | undefined} */
        this.action = undefined;
        this.timer = 0;
        this.role = "status";
        this.addEventListener("mousedown", keepFocus);
        // Not while it's pointed at.
        this.addEventListener("pointerenter", () => clearTimeout(this.timer));
        this.addEventListener("pointerleave", () => this.wait());
    }

    createRenderRoot() {
        return this;
    }

    /**
     * @param {string} text
     * @param {{text: string, run: () => void}} [action]
     */
    show(text, action) {
        this.text = text;
        this.action = action;
        this.classList.add("shown");
        this.requestUpdate();
        this.wait();
    }

    wait() {
        clearTimeout(this.timer);
        this.timer = setTimeout(() => this.hide(), this.action ? ACTION_MS : NOTE_MS);
    }

    hide() {
        clearTimeout(this.timer);
        this.classList.remove("shown");
    }

    render() {
        const {action} = this;
        return html`<span>${this.text}</span>${action ? html`<button type="button" @click=${() => {
            this.hide();
            action.run();
        }}>${action.text}</button>` : nothing}`;
    }
}

customElements.define("rag-toast", ToastElement);
