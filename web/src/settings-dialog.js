/**
 * The settings (settings.js), to change: Preferences, on GNOME. What's changed
 * holds at once, in every window, as in the platforms' own.
 *
 * A setting is a row with a control named for it, and nothing more: to add
 * one, write its row. One that's a list has a checkbox for each thing that may
 * be in it.
 */
import {html} from "lit";
import {appURL} from "./app.js";
import {showDialog} from "./dialog.js";
import {symbol} from "./icons.js";
import {platform} from "./platform.js";
import {changeSettings, onSettings, settings, trouble} from "./settings-file.js";

/** What the platform calls them. */
export const SETTINGS_NAME = platform === "gnome" ? "Preferences" : "Settings";

export async function showSettings() {
    const closed = showDialog(html`
        <dialog class="settings" aria-labelledby="settings-title">
            <header>
                <h1 id="settings-title">${SETTINGS_NAME}</h1>
                <form method="dialog" class="window-buttons"><button class="close" aria-label="Close">${symbol("close-window")}</button></form>
            </header>
            <form name="settings" @change=${change} @submit=${(/** @type {Event} */ e) => e.preventDefault()}>
                <h2>Text</h2>
                <div class="rows">
                    <label>Font <input class="field" name="font" placeholder="The system’s" spellcheck="false" autocomplete="off"></label>
                    <label>Size <input class="field" name="fontSize" type="number" min="6" max="48" required></label>
                </div>
                <h2>Beside the prompt</h2>
                <p>Shown while there’s any</p>
                <div class="rows">
                    <label>Git branch <input name="prompt" value="git" type="checkbox" role="switch"></label>
                    <label>Jujutsu change <input name="prompt" value="jj" type="checkbox" role="switch"></label>
                    <label>Python environment <input name="prompt" value="venv" type="checkbox" role="switch"></label>
                    <label>Conda environment <input name="prompt" value="conda" type="checkbox" role="switch"></label>
                    <label>Nix shell <input name="prompt" value="nix" type="checkbox" role="switch"></label>
                    <label>Container <input name="prompt" value="container" type="checkbox" role="switch"></label>
                </div>
                <p>These are kept in <button type="button" class="link" @click=${openFile}>settings.json</button></p>
                <output name="trouble"></output>
            </form>
            <form method="dialog" class="buttons"><button>Close</button></form>
        </dialog>`);
    const stop = onSettings(fill);
    fill();
    await closed;
    stop();
}

/** The dialog's form, whose controls are the settings. */
const form = () => /** @type {HTMLFormElement} */ (document.forms.namedItem("settings"));

/** Has each control say what its setting is. */
function fill() {
    for (const [name, value] of Object.entries(settings)) {
        for (const control of /** @type {NodeListOf<HTMLInputElement>} */ (form().querySelectorAll(`[name=${name}]`))) {
            if (Array.isArray(value)) control.checked = value.includes(control.value);
            else control.value = String(value);
        }
    }
    say(trouble);
}

/** Sets what a control has been changed to, if it can be that. @param {Event} e */
function change(e) {
    const control = /** @type {HTMLInputElement} */ (e.target);
    if (!control.reportValidity()) return;
    const {name, type, value} = control;
    void changeSettings({[name]: type === "checkbox" ? new FormData(form()).getAll(name) : type === "number" ? Number(value) : value.trim()});
}

/** Opens the file, in whatever the user edits such files with. */
async function openFile() {
    const r = await fetch(appURL("/settings/open"), {method: "POST"}).catch(() => null);
    if (r && !r.ok) say(await r.text());
}

/** @param {string} what is wrong */
function say(what) {
    /** @type {HTMLOutputElement} */ (form().elements.namedItem("trouble")).value = what;
}
