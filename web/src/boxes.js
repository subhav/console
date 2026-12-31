/** The boxes of the address: a shortcut's, under its star, and a host's, under its button. */
import {html, nothing} from "lit";
import {showFlyout} from "./flyout.js";
import {conventions} from "./platform.js";
import {baseName} from "./session.js";
import {HOST_COLORS} from "./settings.js";
import {changeSettings, settings} from "./settings-file.js";
import {changeShortcut} from "./shortcuts.js";

/** @typedef {import("./settings.js").Shortcut} Shortcut */

/**
 * A shortcut, saved already, to change it or take it out.
 * @param {HTMLElement} button
 * @param {string} title
 * @param {Shortcut} shortcut
 * @param {{shells: string[], shell: string}} host what shells its host has, but for the usual one, and that
 */
export async function showShortcut(button, title, shortcut, {shells, shell}) {
    const {name, host, folder, run = ""} = shortcut;
    const own = shortcut.shell ?? "";
    const others = own && !shells.includes(own) ? [own, ...shells] : shells;
    const usual = shell && ` (${baseName(shell)})`;
    const buttons = [
        html`<button type="submit" class="push usual" value="done">Done</button>`,
        html`<button type="button" class="push" value="remove">Remove</button>`,
    ];
    const {chose, fields} = await showFlyout(button, html`
        <h1>${title}</h1>
        <label>Name<input class="field" name="name" autocomplete="off" spellcheck="false" required autofocus .defaultValue=${name} @focus=${selectAll}></label>
        <div class="row">Address<span class="address">${host ? `${host}:` : ""}${folder}</span></div>
        <label>Shell<select name="shell"><option value="">Default${usual}</option>${others.map((s) => html`<option value=${s} ?selected=${s === own}>${baseName(s)}</option>`)}</select></label>
        <label>Run first<textarea class="field code" name="run" rows=${run.split("\n").length} autocomplete="off" spellcheck="false" placeholder="Nothing" .defaultValue=${run} @keydown=${done}></textarea></label>
        <div class="buttons">${conventions.actionFirst ? buttons : buttons.toReversed()}</div>`);
    if (chose === "remove") return changeShortcut(shortcut);
    if (!fields) return;
    const said = (/** @type {string} */ field) => String(fields.get(field) ?? "").trim();
    await changeShortcut(shortcut, {name: said("name") || name, host, folder, shell: said("shell"), run: said("run")});
}

/**
 * A host's: its color, which it has at once.
 * @param {HTMLElement} button
 * @param {string} name what it's called
 * @param {string} host what the app calls it
 */
export async function showHost(button, name, host) {
    const now = settings.hostColors[host] ?? "";
    /** @param {string} color */
    const choose = (color) => {
        const {[host]: _, ...others} = settings.hostColors;
        void changeSettings({hostColors: color ? {...others, [host]: color} : others});
    };
    await showFlyout(button, html`
        <h1>${name}</h1>
        <div class="row" role="radiogroup" aria-label="Color">Color<span class="hues">${["", ...HOST_COLORS].map((color) => {
            const called = color ? color[0].toUpperCase() + color.slice(1) : "None";
            return html`<input type="radio" name="color" value=${color} data-hue=${color || nothing} title=${called} aria-label=${called}
                ?checked=${color === now} ?autofocus=${color === now} @change=${() => choose(color)}>`;
        })}</span></div>
        <div class="buttons"><button type="submit" class="push usual" value="done">Done</button></div>`);
}

/** @param {FocusEvent} e */
const selectAll = (e) => /** @type {HTMLInputElement} */ (e.target).select();

/** A command may have several lines, so Enter alone is as in any other field. @param {KeyboardEvent} e */
function done(e) {
    if (e.key !== "Enter" || e.shiftKey || e.isComposing) return;
    e.preventDefault();
    /** @type {HTMLElement | null | undefined} */ (/** @type {HTMLTextAreaElement} */ (e.target).form?.querySelector("[value=done]"))?.click();
}
