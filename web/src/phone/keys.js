/**
 * <rag-keys>: a row of the keys a phone's keyboard lacks. Each is pressed as if
 * on a keyboard, where the user types, so it does what it does anywhere. Ctrl
 * has the row show the letters it goes with: a phone's keyboard may write
 * words, not letters, to hold it with.
 */
import {LitElement, html, nothing} from "lit";
import {keepFocus} from "../ui/buttons.js";

/** @type {[key: string, shown: string, name?: string][]} */
const KEYS = [
    ["Escape", "esc"], ["Tab", "tab"], ["Control", "ctrl"],
    ["ArrowUp", "↑", "Up"], ["ArrowDown", "↓", "Down"], ["ArrowLeft", "←", "Left"], ["ArrowRight", "→", "Right"], ["Enter", "⏎", "Enter"],
];

/** What goes with Ctrl, those used most first. */
const LETTERS = [..."cdzrlaewukxoghnpbfstvyjiqm\\[]"];

export class KeysElement extends LitElement {
    /** @param {(key: string, ctrl: boolean) => void} press */
    constructor(press) {
        super();
        this.press = press;
        this.ctrl = false;
        this.role = "toolbar";
        this.ariaLabel = "Keys";
    }

    createRenderRoot() {
        return this;
    }

    /** @param {string} key */
    tap(key) {
        const ctrl = this.ctrl;
        this.ctrl = !ctrl && key === "Control";
        this.requestUpdate();
        if (key !== "Control") this.press(key, ctrl);
    }

    render() {
        const button = (/** @type {string} */ key, /** @type {string} */ shown, name = "") => html`
            <button type="button" aria-label=${name || nothing} aria-pressed=${key === "Control" ? String(this.ctrl) : nothing}
                @mousedown=${keepFocus} @click=${() => this.tap(key)}>${shown}</button>`;
        if (!this.ctrl) return html`<div class="keys">${KEYS.map(([key, shown, name]) => button(key, shown, name))}</div>`;
        return html`<div class="keys">${button("Control", "ctrl")}<div class="letters">${LETTERS.map((l) => button(l, `^${l.toUpperCase()}`, `Ctrl-${l.toUpperCase()}`))}</div></div>`;
    }
}

customElements.define("rag-keys", KeysElement);
