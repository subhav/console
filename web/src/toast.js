/**
 * <rag-toast>: a note, over the bottom of the window, for a moment:
 * feedback for an action with nothing else to show for it ("Copied"),
 * perhaps with a button to undo it.
 */
import {LitElement, html, nothing} from "lit";

/** How long a note shows; and one with a button, which takes longer to reach. */
const NOTE_MS = 2500;
const ACTION_MS = 8000;

export class ToastElement extends LitElement {
    constructor() {
        super();
        this.text = "";
        /** @type {{text: string, run: () => void} | undefined} */
        this.action = undefined;
        this.timer = 0;
        this.role = "status";
        // Not while it's pointed at.
        this.addEventListener("pointerenter", () => clearTimeout(this.timer));
        this.addEventListener("pointerleave", () => this.wait());
    }

    // Render into light DOM so app.css applies directly.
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
        return html`<span>${this.text}</span>${action ? html`<button type="button" @mousedown=${keepFocus} @click=${() => {
            this.hide();
            action.run();
        }}>${action.text}</button>` : nothing}`;
    }
}

/**
 * For a button's mousedown: clicking it leaves the focus where the user
 * types, as the platform's toolbars do.
 * @param {Event} e
 */
export function keepFocus(e) {
    e.preventDefault();
}

customElements.define("rag-toast", ToastElement);
