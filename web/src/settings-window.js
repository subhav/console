/**
 * The settings' window: the settings (settings.js), to change. It's the system's
 * own window, with this page in it, or a browser's popup. What's changed holds at
 * once, in every window.
 *
 * A setting is a row with a control named for it, and nothing more: to add
 * one, write its row. One that's a list has a checkbox for each thing that may
 * be in it.
 */
import {html, render} from "lit";
import {appURL} from "./app.js";
import {dropDown} from "./dropdown.js";
import {symbol} from "./icons.js";
import {bindings} from "./keymap.js";
import {dispatch} from "./keys.js";
import {takeLook} from "./look.js";
import {changeSettings, onSettings, settings, trouble} from "./settings-file.js";
import {onTold} from "./window.js";

/** The last change, being saved. */
let saving = Promise.resolve();

/** @param {import("./window.js").ConsoleWindow} win */
export function showSettings(win) {
    takeLook(win.frame);
    win.setTitle("Settings");
    window.name = "settings"; // which openSettings finds it by, and Wails' streams have added to
    render(html`
        <form class="settings" name="settings" @change=${change} @submit=${(/** @type {Event} */ e) => e.preventDefault()}>
            <h2>Text</h2>
            <div class="rows">
                <label>Font <input class="field" name="font" placeholder="Default" spellcheck="false" autocomplete="off"></label>
                <label>Size <input class="field" name="fontSize" type="number" min="6" max="48" required></label>
            </div>
            <h2>Shell status</h2>
            <div class="rows">
                <label>Show in
                    <span class="select"><select class="field" name="statusIn">
                        <option value="bar">${win.app ? "Address bar" : "Status bar"}</option>
                        <option value="prompt">Prompt</option>
                    </select>${symbol("chevron")}</span>
                </label>
                <label>Git branch <input name="status" value="git" type="checkbox" switch role="switch"></label>
                <label>Jujutsu change <input name="status" value="jj" type="checkbox" switch role="switch"></label>
                <label>Python virtual environment <input name="status" value="venv" type="checkbox" switch role="switch"></label>
                <label>Conda environment <input name="status" value="conda" type="checkbox" switch role="switch"></label>
                <label>Nix shell <input name="status" value="nix" type="checkbox" switch role="switch"></label>
                <label>Container <input name="status" value="container" type="checkbox" switch role="switch"></label>
            </div>
            <button type="button" class="link" @click=${openFile}>Open settings.json</button>
            <output name="trouble"></output>
        </form>`, document.body);
    for (const select of form().querySelectorAll("select")) dropDown(select);
    onSettings(fill);
    fill();
    win.grow(form().scrollHeight - innerHeight); // as tall as it all is

    const close = async () => {
        if (document.activeElement instanceof HTMLElement) document.activeElement.blur(); // what's typed there is meant
        await saving;
        win.close();
    };
    addEventListener("keydown", (e) => void dispatch(e, bindings("settings", {close: () => void close()})));
    addEventListener("contextmenu", (e) => {
        if (!/** @type {Element} */ (e.target).matches(".field")) e.preventDefault(); // the browser's is for web pages
    });
    // From a Mac's menu bar.
    onTold("action", (name) => {
        if (name === "closeTab") void close();
        if (name === "newWindow") win.open({});
    });
}

/** The form, whose controls are the settings. */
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
    saving = changeSettings({[name]: type === "checkbox" ? new FormData(form()).getAll(name) : type === "number" ? Number(value) : value.trim()});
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
