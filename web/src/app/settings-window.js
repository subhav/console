/**
 * The settings' window: the settings (settings.js), to change. It's the system's
 * own window, with this page in it, or a browser's popup. What's changed holds at
 * once, in every window.
 *
 * To add a setting, write a row for it in groups(). A row is a control that shows its
 * setting, and saves it when it's changed. Once it's saved, everything is drawn again
 * from the settings: nothing else keeps track of what a control shows.
 */
import {LitElement, html, nothing} from "lit";
import {live} from "lit/directives/live.js";
import {appURL, listFonts, listHosts, listSessions, localPlace} from "./app.js";
import {drawControls} from "../ui/controls.js";
import {APP_KEYS} from "./app-keymap.js";
import {bindings, dispatch} from "../ui/keys.js";
import {launched} from "./launch.js";
import {takeLook} from "./look.js";
import {conventions} from "../ui/platform.js";
import {changeSettings, onSettings, settings, trouble, trying} from "./settings-file.js";
import {themesByLight} from "./themes.js";
import {onTold} from "./window.js";

/** @typedef {import("./settings.js").Settings} Settings */
/** @typedef {[value: string, text: string]} Option */

/** The last change, being saved. */
let saving = Promise.resolve();

/** @param {Partial<Settings>} changes */
function save(changes) {
    saving = changeSettings(changes);
}

/* The kinds of row. */

/** A drop-down. @param {string} label @param {keyof Settings} name @param {Option[]} options */
const choice = (label, name, options) => html`
    <label>${label}
        <select name=${name} @change=${(/** @type {Event} */ e) => save({[name]: inputOf(e).value})}>
            ${options.map(([value, text]) => html`<option value=${value} .selected=${live(String(settings[name]) === value)}>${text}</option>`)}
        </select>
    </label>`;

/**
 * A drop-down of names, or none of them. If the one that's set isn't among them, or it's several, it's added.
 * @param {string} label @param {"font" | "lightTheme" | "darkTheme" | "host" | "shell"} name @param {string[]} names @param {string} [none] what none of them is called
 */
const namedChoice = (label, name, names, none = "Default") => {
    const chosen = String(settings[name]);
    const all = chosen && !names.includes(chosen) ? [...names, chosen] : names;
    return choice(label, name, [["", none], ...all.map((name) => /** @type {Option} */ ([name, name.replaceAll(",", ", ")]))]);
};

/** A switch. @param {string} label @param {"alwaysShowTabBar" | "accentTitleBar"} name */
const toggle = (label, name) => html`
    <label>${label}
        <input type="checkbox" switch role="switch" name=${name} .checked=${live(settings[name])}
            @change=${(/** @type {Event} */ e) => save({[name]: inputOf(e).checked})}>
    </label>`;

/** A switch for each thing that may be in a list. @param {"status" | "experiments"} name @param {Option[]} options */
const toggles = (name, options) => options.map(([value, text]) => html`
    <label>${text}
        <input type="checkbox" switch role="switch" name=${name} value=${value} .checked=${live(settings[name].some((on) => on === value))}
            @change=${(/** @type {Event} */ e) => save({[name]: new FormData(/** @type {HTMLFormElement} */ (inputOf(e).form)).getAll(name)})}>
    </label>`);

/** @param {string} label @param {"folder" | "phoneAddress"} name @param {string} placeholder */
const textField = (label, name, placeholder) => html`
    <label>${label}
        <input class="field" name=${name} placeholder=${placeholder} spellcheck="false" autocomplete="off" .value=${live(settings[name])}
            @change=${(/** @type {Event} */ e) => save({[name]: inputOf(e).value.trim()})}>
    </label>`;

/** @param {string} label @param {"fontSize" | "lineSpacing"} name @param {{min: number, max: number, step?: number}} range */
const numberField = (label, name, {min, max, step = 1}) => html`
    <label>${label}
        <input class="field" type="number" name=${name} min=${min} max=${max} step=${step} required .value=${live(String(settings[name]))}
            @change=${(/** @type {Event} */ e) => inputOf(e).reportValidity() && save({[name]: inputOf(e).valueAsNumber})}>
    </label>`;

/** @param {Event} e */
const inputOf = (e) => /** @type {HTMLInputElement} */ (e.currentTarget);

class SettingsElement extends LitElement {
    /** @param {boolean} inApp whether the consoles are in the app's own windows, not a browser's tabs */
    constructor(inApp) {
        super();
        this.className = "settings";
        this.inApp = inApp;
        /** The group that's shown, by its place in the list. */
        this.group = 0;
        /** What this computer has to choose from. */
        this.fonts = /** @type {string[]} */ ([]);
        this.themes = /** @type {{light: string[], dark: string[]}} */ ({light: [], dark: []});
        this.hosts = /** @type {string[]} */ ([]);
        this.shells = /** @type {string[]} */ ([]);
        /** Why the file couldn't be opened, or "". */
        this.notOpened = "";
        onSettings(() => {
            this.notOpened = "";
            this.requestUpdate();
        });
    }

    createRenderRoot() {
        return this;
    }

    /** Finds what there is to choose from. The shells come later, as it may have to connect for them. */
    async load() {
        listSessions(localPlace().host).then(({shells}) => {
            this.shells = shells;
            this.requestUpdate();
        }, console.warn);
        const [themes, fonts, hosts] = await Promise.all([themesByLight(), listFonts().catch(() => []), listHosts().catch(() => [])]);
        Object.assign(this, {themes, fonts, hosts: [...new Set(hosts.map((h) => h.name))].filter(Boolean)});
    }

    /** The settings, as they're listed. @returns {{name: string, rows: unknown}[]} */
    groups() {
        const {inApp, fonts, themes, hosts, shells} = this;
        return [
            {name: "General", rows: [
                choice("When a window closes", "keepSessions", [["never", "End sessions"], ["remote", "Keep remote sessions"], ["always", "Keep sessions"]]),
                inApp ? toggle("Always show tab bar", "alwaysShowTabBar") : nothing,
                choice("Open files in", "openFiles", [["", "Automatic"], ["app", "Default app"], ["editor", "Editor"], ["panel", inApp ? "Side panel" : "Browser tab"]]),
            ]},
            {name: "Text", rows: [
                namedChoice("Font", "font", fonts),
                numberField("Size", "fontSize", {min: 6, max: 48}),
                numberField("Line spacing", "lineSpacing", {min: 1, max: 3, step: 0.05}),
            ]},
            {name: "Colors", rows: [
                choice("Appearance", "appearance", [["system", "System"], ["light", "Light"], ["dark", "Dark"]]),
                namedChoice("Light theme", "lightTheme", themes.light),
                namedChoice("Dark theme", "darkTheme", themes.dark),
                conventions.accentTitleBar && launched().accent ? toggle("Tint title bar when transparency is off", "accentTitleBar") : nothing,
            ]},
            {name: "Shell", rows: [
                namedChoice("New windows open on", "host", hosts, "This computer"),
                namedChoice("Preferred shell", "shell", shells),
                textField("Starting folder", "folder", "Home"),
            ]},
            {name: "Shell status", rows: [
                choice("Show in", "statusIn", [["bar", inApp ? "Address bar" : "Status bar"], ["prompt", "Prompt"]]),
                toggles("status", [["git", "Git branch"], ["jj", "Jujutsu change"], ["venv", "Python virtual environment"], ["conda", "Conda environment"], ["nix", "Nix shell"], ["container", "Container"]]),
            ]},
            {name: "Experiments", rows: [
                toggles("experiments", [["layout", "Sidebar and split tabs"], ["agents", "Agents"], ["manual", "Man pages at the prompt (F1)"], ["phone", "Phones"]]),
                trying("phones") ? textField("Address for phones", "phoneAddress", "https://") : nothing,
                inApp && conventions.colorsAsTheyAre ? toggles("experiments", [["srgb", "Assume sRGB display (after restart)"]]) : nothing,
            ]},
        ];
    }

    /** @param {number} group */
    show(group) {
        this.group = group;
        this.requestUpdate();
    }

    /** Opens settings.json, in whatever the user edits such files with. */
    async openFile() {
        const r = await fetch(appURL("/settings/open"), {method: "POST"}).catch(() => null);
        this.notOpened = r && !r.ok ? await r.text() : "";
        this.requestUpdate();
    }

    render() {
        const groups = this.groups();
        return html`
            <nav aria-label="Settings">
                <div>${groups.map(({name}, i) => html`
                    <label><input type="radio" name="group" .checked=${i === this.group} @change=${() => this.show(i)}>${name}</label>`)}</div>
                <button type="button" @click=${this.openFile}>Open settings.json</button>
            </nav>
            <form name="settings" @submit=${(/** @type {Event} */ e) => e.preventDefault()}>
                ${groups.map(({name, rows}, i) => html`
                    <section ?hidden=${i !== this.group}><h2>${name}</h2><div class="rows">${rows}</div></section>`)}
                <output>${this.notOpened || trouble}</output>
            </form>`;
    }

    firstUpdated() {
        drawControls(/** @type {HTMLFormElement} */ (this.querySelector("form")));
    }
}

customElements.define("rag-settings", SettingsElement);

/** @param {import("./window.js").ConsoleWindow} win */
export async function showSettings(win) {
    takeLook(win.frame);
    win.setTitle("Settings");
    window.name = "settings"; // which openSettings finds it by, and Wails' streams have added to
    const element = new SettingsElement(win.app);
    await element.load();
    document.body.append(element);

    const close = async () => {
        if (document.activeElement instanceof HTMLElement) document.activeElement.blur(); // which saves what's typed there
        await saving;
        win.close();
    };
    addEventListener("keydown", (e) => void dispatch(e, bindings(APP_KEYS.settings, {close: () => void close()})));
    addEventListener("contextmenu", (e) => {
        if (!/** @type {Element} */ (e.target).matches(".field")) e.preventDefault(); // the browser's is for web pages
    });
    // From a Mac's menu bar.
    onTold("action", (name) => {
        if (name === "closeTab") void close();
        if (name === "newWindow") win.open({});
    });
}
