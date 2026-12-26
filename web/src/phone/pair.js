/**
 * <rag-pair>: what a phone that isn't paired shows: how to pair it. The link in
 * the QR code does so by itself. The app on the home screen may not have the
 * browser's key, and has no address to open a link at, so a code can be typed.
 */
import {LitElement, html, nothing} from "lit";
import {computer, label} from "./look.js";

/** Whether the phone is paired, as far as the computer says: if it can't be reached, it may be. */
export async function paired() {
    try {
        return (await fetch("/sessions")).status !== 401;
    } catch {
        return true;
    }
}

export class PairElement extends LitElement {
    /**
     * @param {() => void} done called once it's paired
     * @param {string} [code] to pair with now
     */
    constructor(done, code = "") {
        super();
        this.done = done;
        this.pairing = false;
        this.problem = "";
        if (code) this.pair(code);
    }

    createRenderRoot() {
        return this;
    }

    /** @param {string} code */
    async pair(code) {
        this.pairing = true;
        this.problem = "";
        this.requestUpdate();
        try {
            const r = await fetch("/pair", {method: "POST", body: code});
            if (r.ok) return this.done();
            this.problem = (await r.text()).trim();
        } catch {
            this.problem = "The computer can't be reached.";
        }
        this.pairing = false;
        this.requestUpdate();
    }

    render() {
        return html`
            <h1>${computer()}</h1>
            <p>This phone isn't paired. On your computer, choose <b>Phones</b> in the console's palette, and scan the code it shows, or type it here.</p>
            <form @submit=${(/** @type {SubmitEvent} */ e) => {
                e.preventDefault();
                const code = String(new FormData(/** @type {HTMLFormElement} */ (e.target)).get("code"));
                if (code.trim()) this.pair(code);
            }}>
                <input name="code" aria-label="Code" placeholder="Code" autocomplete="off" autocorrect="off" autocapitalize="characters" spellcheck="false" enterkeyhint="go">
                <button class="primary" ?disabled=${this.pairing}>${label("Pair")}</button>
            </form>
            ${this.problem ? html`<p class="problem" role="alert">${this.problem}</p>` : nothing}`;
    }
}

customElements.define("rag-pair", PairElement);
