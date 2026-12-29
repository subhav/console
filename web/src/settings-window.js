/**
 * The settings' window: the settings (settings.js), to change. It's the system's
 * own window, with this page in it, or a browser's popup. What's changed holds at
 * once, in every window.
 *
 * A setting is a row with a control named for it, and nothing more: to add
 * one, write its row in GROUPS. One that's a list has a checkbox for each thing
 * that may be in it. The groups are in a list at the side, and one is shown.
 */
import {html, render} from "lit";
import {appURL} from "./app.js";
import {drawControls} from "./controls.js";
import {bindings} from "./keymap.js";
import {dispatch} from "./keys.js";
import {takeLook} from "./look.js";
import {changeSettings, onSettings, settings, trouble} from "./settings-file.js";
import {themesByLight} from "./themes.js";
import {onTold} from "./window.js";

/** The themes there are to choose from. @type {Awaited<ReturnType<typeof themesByLight>>} */
let themes = {light: [], dark: []};

/** @param {string} label @param {string} name @param {string[]} names */
const themeRow = (label, name, names) => html`
    <label>${label}
        <select name=${name}><option value="">Default</option>${names.map((name) => html`<option>${name}</option>`)}</select>
    </label>`;

/**
 * The settings, as they're listed.
 * @type {{name: string, rows: (win: import("./window.js").ConsoleWindow) => unknown}[]}
 */
const GROUPS = [
    {name: "Text", rows: () => html`
        <label>Font <input class="field" name="font" placeholder="Default" spellcheck="false" autocomplete="off"></label>
        <label>Size <input class="field" name="fontSize" type="number" min="6" max="48" required></label>`},
    {name: "Colors", rows: () => [themeRow("Light theme", "lightTheme", themes.light), themeRow("Dark theme", "darkTheme", themes.dark)]},
    {name: "Shell status", rows: (win) => html`
        <label>Show in
            <select name="statusIn">
                <option value="bar">${win.app ? "Address bar" : "Status bar"}</option>
                <option value="prompt">Prompt</option>
            </select>
        </label>
        ${[["git", "Git branch"], ["jj", "Jujutsu change"], ["venv", "Python virtual environment"], ["conda", "Conda environment"], ["nix", "Nix shell"], ["container", "Container"]]
            .map(([value, name]) => html`<label>${name} <input type="checkbox" switch role="switch" name="status" value=${value}></label>`)}`},
];

/** The last change, being saved. */
let saving = Promise.resolve();

/** @param {import("./window.js").ConsoleWindow} win */
export async function showSettings(win) {
    takeLook(win.frame);
    themes = await themesByLight();
    win.setTitle("Settings");
    window.name = "settings"; // which openSettings finds it by, and Wails' streams have added to
    render(html`
        <div class="settings">
            <nav aria-label="Settings" @change=${turn}>
                ${GROUPS.map(({name}, i) => html`<label><input type="radio" name="group" value=${i} ?checked=${!i}>${name}</label>`)}
                <button type="button" class="link" @click=${openFile}>Open settings.json</button>
            </nav>
            <form name="settings" @change=${change} @submit=${(/** @type {Event} */ e) => e.preventDefault()}>
                ${GROUPS.map(({name, rows}, i) => html`<section ?hidden=${i}><h2>${name}</h2><div class="rows">${rows(win)}</div></section>`)}
                <output name="trouble"></output>
            </form>
        </div>`, document.body);
    drawControls(form());
    onSettings(fill);
    fill();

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

/** Shows the group that's chosen, alone. @param {Event} e */
function turn(e) {
    const chosen = Number(/** @type {HTMLInputElement} */ (e.target).value);
    form().querySelectorAll("section").forEach((section, i) => section.hidden = i !== chosen);
}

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
