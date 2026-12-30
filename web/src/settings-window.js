/**
 * The settings' window: the settings (settings.js), to change. It's the system's
 * own window, with this page in it, or a browser's popup. What's changed holds at
 * once, in every window.
 *
 * A setting is a row with a control named for it, and nothing more: to add
 * one, write its row in GROUPS. One that's a list has a checkbox for each thing
 * that may be in it. The groups are in a list at the side, and one is shown.
 */
import {html, nothing, render} from "lit";
import {appURL, listFonts, listSessions, localPlace} from "./app.js";
import {drawControls} from "./controls.js";
import {bindings} from "./keymap.js";
import {dispatch} from "./keys.js";
import {takeLook} from "./look.js";
import {changeSettings, onSettings, settings, trouble, trying} from "./settings-file.js";
import {themesByLight} from "./themes.js";
import {onTold} from "./window.js";

/** What there is on this computer to choose from: its themes, its fonts, and the shells it has, or its WSL. */
const there = {
    themes: /** @type {Awaited<ReturnType<typeof themesByLight>>} */ ({light: [], dark: []}),
    fonts: /** @type {string[]} */ ([]),
    shells: /** @type {string[]} */ ([]),
};

/** @typedef {import("./settings.js").Settings} Settings */

/** @param {string} label @param {keyof Settings} name @param {[value: string, text: string][]} options */
const choice = (label, name, options) => html`
    <label>${label} <select name=${name}>${options.map(([value, text]) => html`<option value=${value}>${text}</option>`)}</select></label>`;

/**
 * One of the names there are, or the usual; or what's set, though there's none of that name.
 * @param {string} label @param {"font" | "lightTheme" | "darkTheme" | "shell"} name @param {string[]} names
 */
const named = (label, name, names) => {
    const set = settings[name];
    return choice(label, name, [["", "Default"], ...[...names, ...set && !names.includes(set) ? [set] : []].map((n) => /** @type {[string, string]} */ ([n, n]))]);
};

/**
 * The settings, as they're listed.
 * @type {{name: string, rows: (win: import("./window.js").ConsoleWindow) => unknown}[]}
 */
const GROUPS = [
    {name: "General", rows: (win) => html`
        ${choice("When a window closes", "keepSessions", [["never", "End sessions"], ["remote", "Keep remote sessions"], ["always", "Keep sessions"]])}
        ${win.app ? html`<label>Always show tab bar <input type="checkbox" switch role="switch" name="alwaysShowTabBar"></label>` : nothing}
        ${choice("Open files in", "openFiles", [["", "Automatic"], ["app", "Default app"], ["editor", "Editor"], ["panel", win.app ? "Side panel" : "Browser tab"]])}`},
    {name: "Text", rows: () => html`
        ${named("Font", "font", there.fonts)}
        <label>Size <input class="field" name="fontSize" type="number" min="6" max="48" required></label>
        <label>Line spacing <input class="field" name="lineSpacing" type="number" min="1" max="3" step="0.05" required></label>`},
    {name: "Colors", rows: () => [
        choice("Appearance", "appearance", [["system", "System"], ["light", "Light"], ["dark", "Dark"]]),
        named("Light theme", "lightTheme", there.themes.light), named("Dark theme", "darkTheme", there.themes.dark),
    ]},
    {name: "Shell", rows: () => html`
        ${named("Shell", "shell", there.shells)}
        <label>Starting folder <input class="field" name="folder" placeholder="Home" spellcheck="false" autocomplete="off"></label>`},
    {name: "Shell status", rows: (win) => html`
        ${choice("Show in", "statusIn", [["bar", win.app ? "Address bar" : "Status bar"], ["prompt", "Prompt"]])}
        ${[["git", "Git branch"], ["jj", "Jujutsu change"], ["venv", "Python virtual environment"], ["conda", "Conda environment"], ["nix", "Nix shell"], ["container", "Container"]]
            .map(([value, name]) => html`<label>${name} <input type="checkbox" switch role="switch" name="status" value=${value}></label>`)}`},
    {name: "Experiments", rows: () => html`
        ${[["layout", "Sidebar and split tabs"], ["agents", "Agents"], ["phone", "Phones"]]
            .map(([value, name]) => html`<label>${name} <input type="checkbox" switch role="switch" name="experiments" value=${value}></label>`)}
        ${trying("phones") ? html`<label>Address for phones <input class="field" name="phoneAddress" placeholder="https://" spellcheck="false" autocomplete="off"></label>` : nothing}`},
];

/** The last change, being saved. */
let saving = Promise.resolve();

/** @param {import("./window.js").ConsoleWindow} win */
export async function showSettings(win) {
    takeLook(win.frame);
    [there.themes, there.fonts] = await Promise.all([themesByLight(), listFonts().catch(() => [])]);
    win.setTitle("Settings");
    window.name = "settings"; // which openSettings finds it by, and Wails' streams have added to
    const draw = () => render(html`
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
    draw();
    drawControls(form());
    const update = () => {
        draw(); // what's set may be nothing there was to choose
        fill();
    };
    onSettings(update);
    fill();
    // It may have to connect for these.
    listSessions(localPlace().host).then(({shells}) => {
        there.shells = shells;
        update();
    }, console.warn);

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
            if (Array.isArray(value)) control.checked = value.some((v) => v === control.value);
            else if (typeof value === "boolean") control.checked = value;
            else control.value = String(value);
        }
    }
    say(trouble);
}

/** Sets what a control has been changed to, if it can be that. @param {Event} e */
function change(e) {
    const control = /** @type {HTMLInputElement} */ (e.target);
    if (!control.reportValidity()) return;
    const {type, value} = control;
    const name = /** @type {keyof Settings} */ (control.name);
    saving = changeSettings({[name]: Array.isArray(settings[name]) ? new FormData(form()).getAll(name)
        : type === "checkbox" ? control.checked : type === "number" ? Number(value) : value.trim()});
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
