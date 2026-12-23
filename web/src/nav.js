/**
 * <rag-nav>: the bar about the tab in front, under the tabs, or in the
 * window's title bar with them under it, as the platform's style sheet has
 * it: back, forward and home, through its folders; its address; and the
 * window's menu.
 *
 * The address is the host, if it's not the user's machine, and the folder
 * commands run in. It's edited as one, "devbox:~/src": from the folder, that
 * much is selected, to go to another, which runs no command; from the host's
 * button, all of it, to go to another host, in a window of its own. Before
 * anything's typed, the one offers folders the shell has been in, and the
 * other, the host's sessions and other hosts (places.js). What's typed may be
 * either, so each row says what it does; the first is what Enter does.
 * At its end is the shell's state worth showing (the repo's branch, say).
 *
 * @typedef {import("./picker.js").Choice} Choice
 */
import {LitElement, html, nothing} from "lit";
import {ring, symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {choiceParts, matching, sameChoice} from "./picker.js";
import {tip} from "./platform.js";
import {windowButtons} from "./title-bar.js";
import {keepFocus} from "./toast.js";

/** How many of the folders the shell has been in are offered. */
const RECENT = 6;

const canvas = document.createElement("canvas").getContext("2d");

export class NavElement extends LitElement {
    /**
     * @param {import("./menu.js").MenuElement} menu the window's
     * @param {import("./places.js").Places} places where one can go from it
     * @param {object} on
     * @param {() => void} on.newTab
     * @param {(e: MouseEvent) => void} on.newMenu
     * @param {(text: string) => void} on.note
     * @param {import("./window.js").Frame} [frame] if the page draws the title bar
     */
    constructor(menu, places, on, frame) {
        super();
        this.menu = menu;
        this.on = on;
        this.frame = frame;
        /** @type {import("./client.js").Client | null} the console in front */
        this.client = null;
        this.places = places;
        /** Whether the address is being typed. */
        this.editing = false;
        /** Whether the press on the box is what began that: its click selects all. */
        this.clicked = false;
        /** @type {"path" | "host"} which part of it that began from */
        this.from = "path";
        /** Whether the list is open. */
        this.open = false;
        /**
         * What's typed, once the shell has said which folders it may go on
         * to; null until something is.
         * @type {{host: string, path: string, here: boolean, folders: string[]} | null}
         */
        this.typed = null;
        /** @type {Promise<void>} when typed is what's in the box */
        this.known = Promise.resolve();
        /** @type {Choice[]} all the list has, in order */
        this.shown = [];
        /** Which of them is selected, or -1. */
        this.at = -1;
        /** Whether the user selected it. */
        this.moved = false;
        this.fitted = new ResizeObserver(() => this.fit());
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    get input() {
        return /** @type {HTMLInputElement} */ (this.querySelector("input"));
    }

    get session() {
        return /** @type {import("./client.js").Client} */ (this.client).session;
    }

    firstUpdated() {
        this.menu.under(/** @type {HTMLElement} */ (this.querySelector(".more")));
        this.fitted.observe(this.input);
    }

    /** Lists what's offered: what the user selected stays so as more comes. */
    willUpdate() {
        const was = this.moved ? this.shown[this.at] : undefined;
        this.shown = this.open ? this.choices() : [];
        this.at = was ? this.shown.findIndex((c) => c.run && sameChoice(c, was)) : -1;
        this.moved = this.at >= 0;
        if (!this.moved && this.typed) this.at = this.shown.findIndex((c) => c.run);
    }

    updated() {
        this.fit();
        this.querySelector("[aria-selected=true]")?.scrollIntoView({block: "nearest"});
    }

    /** The folder, home as ~. */
    get path() {
        return this.session.short(this.session.dir);
    }

    /** What's before it, in full: the host, if it has a name. */
    get prefix() {
        const {host} = this.places;
        return host ? `${host}:` : "";
    }

    /**
     * Shows the path, unless it's being edited: what's cut, if it doesn't
     * fit, is from its middle, as where it ends says the most.
     */
    fit() {
        const {input, path} = this;
        if (this.editing || !canvas) return;
        const style = getComputedStyle(input);
        canvas.font = `${style.fontSize} ${style.fontFamily}`;
        const room = input.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
        const fits = (/** @type {string} */ s) => canvas.measureText(s).width <= room;
        const parts = path.split("/");
        let shown = path;
        for (let i = 2; i < parts.length && !fits(shown); i++) shown = [parts[0], "…", ...parts.slice(i)].join("/");
        if (input.value !== shown) input.value = shown;
    }

    /**
     * Edits the address, from its path, or its host.
     * @param {"path" | "host"} from
     */
    edit(from) {
        this.begin(from);
        this.input.focus();
        this.select();
    }

    /** @param {"path" | "host"} from */
    begin(from) {
        this.editing = true;
        this.from = from;
        this.open = false;
        this.typed = null;
        this.known = Promise.resolve();
        this.input.value = this.prefix + this.path;
        this.places.listHosts();
        this.requestUpdate();
    }

    /** Selects what's to be typed over: another host has other folders. */
    select() {
        this.input.setSelectionRange(this.from === "path" ? this.prefix.length : 0, this.input.value.length);
    }

    focused() {
        if (!this.editing) this.begin("path");
    }

    blurred() {
        // The page's losing the focus isn't leaving the box.
        if (document.activeElement === this.input) return;
        this.editing = false;
        this.close();
    }

    /** Done with the address: back to where commands are typed. */
    leave() {
        this.client?.view.focusInput();
        this.input.blur(); // if there's nowhere to
    }

    close() {
        this.open = false;
        this.requestUpdate();
    }

    /** Opens the list. */
    offer() {
        if (this.from === "host") this.places.listSessions();
        this.open = true;
        this.requestUpdate();
    }

    /**
     * What there is to choose from, by what's typed.
     * @returns {Choice[]}
     */
    choices() {
        const {typed, places} = this;
        /** @returns {(path: string) => Choice} */
        const folder = (/** @type {string} */ group) => (path) => ({group, text: path, run: () => this.go(path)});
        if (!typed) return this.from === "host" ? [...places.sessionChoices(), ...places.hostChoices()] : this.recent().map(folder("Recent folders"));
        const {host, path, here, folders} = typed;
        if (host) return [places.connect(host, path)];
        // A folder that's there, or as good as said to be: "src/", "..".
        const there = folders.includes(path) || /(^|\/)\.{0,2}$/.test(path);
        const paths = [...there ? [path] : [], ...folders.filter((f) => f !== path)];
        const hosts = here ? [] : matching(places.hostChoices(path), path);
        // With nothing it could be, the shell says there's no such folder.
        if (!paths.length && !hosts.length) paths.push(path);
        return [...paths.map(folder(`Go to folder${places.host && ` on ${places.host}`}`)), ...hosts];
    }

    /** The folders the shell has been in, the last first. */
    recent() {
        const {session} = this;
        const dirs = session.commandList.map((c) => c.dir).reverse();
        return [...new Set([...dirs, session.home])].filter((d) => d && d !== session.dir).slice(0, RECENT).map((d) => session.short(d));
    }

    /**
     * The host and path typed: a host, if it's another, is before a colon.
     * Without one, it may be either, unless it's here: a path after this
     * host's own name, or if that has none, where one was.
     * @param {string} text
     */
    parse(text) {
        text = text.trim();
        const {prefix} = this;
        if (prefix && text.startsWith(prefix)) return {host: "", path: text.slice(prefix.length), here: true};
        const [, host = "", path = text] = /^([^\s/:~-][^\s/:]*):(.*)$/.exec(text) ?? [];
        return {host, path, here: !prefix && this.from === "path"};
    }

    /** Offers what the text typed so far may be. */
    changed() {
        const text = this.input.value;
        this.moved = false;
        this.known = (async () => {
            const {host, path, here} = this.parse(text);
            const folders = path && !host ? await this.session.folders(path) : [];
            if (!this.editing || this.input.value !== text) return; // more has been typed since
            this.typed = host || path ? {host, path, here, folders} : null;
            this.offer();
        })();
    }

    /**
     * Opens the list from a part, or puts it away.
     * @param {"path" | "host"} from
     */
    toggle(from) {
        if (this.open && this.from === from && !this.typed) return this.close();
        this.edit(from);
        this.offer();
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.isComposing || e.ctrlKey || e.metaKey || e.altKey) return;
        if (e.key === "Enter") this.enter();
        else if (e.key === "Escape") {
            if (this.open) this.close();
            else this.leave();
        } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            if (this.open) this.step(e.key === "ArrowDown" ? 1 : -1);
            else this.offer();
        } else if (e.key === "Tab" && !e.shiftKey && this.typed) this.complete();
        else return;
        e.preventDefault();
    }

    /**
     * Does what the row selected says; with the list closed, what the first
     * would. Until something's typed or selected, there's nowhere to go.
     */
    async enter() {
        const text = this.input.value;
        await this.known;
        await this.updateComplete;
        if (!this.editing || this.input.value !== text) return;
        const choice = this.open ? this.shown[this.at] : this.typed ? this.choices().find((c) => c.run) : undefined;
        if (choice) this.choose(choice);
        else this.leave();
    }

    /** As a shell completes: the folder the user selected, or the only one, or all they have in common. */
    async complete() {
        await this.known;
        const {input, typed, shown, prefix} = this;
        if (!typed?.folders.length) return;
        const {path, folders} = typed;
        const selected = this.moved ? shown[this.at].text : "";
        const one = folders.includes(selected) ? selected : folders.length === 1 ? folders[0] : "";
        input.value = (input.value.startsWith(prefix) ? prefix : "") + (one ? `${one}/` : common(folders, path));
        this.changed();
    }

    /** Selects the next row there's something to do in, or the one before, around the ends. @param {number} by */
    step(by) {
        const n = this.shown.length;
        let at = this.at < 0 && by < 0 ? 0 : this.at;
        for (let k = 0; k < n; k++) {
            at = (at + by + n) % n;
            if (!this.shown[at].run) continue;
            this.at = at;
            this.moved = true;
            return this.requestUpdate();
        }
    }

    /** @param {Choice} choice */
    choose(choice) {
        if (!choice.run) return;
        this.leave();
        choice.run();
    }

    /** Goes to a folder, as typed. @param {string} path */
    go(path) {
        if (path === this.path) return;
        if (!this.session.connected || this.session.connecting) return this.on.note("There's no shell here to go to a folder");
        this.move(() => this.session.goTo(path.length > 1 ? path.replace(/\/+$/, "") || "/" : path));
    }

    /** @param {() => void} go */
    move(go) {
        if (this.session.running) this.on.note("The folder can't change while a command runs");
        else go();
    }

    /** @param {string} name @param {Parameters<typeof symbol>[0]} icon @param {boolean} on @param {() => void} run @param {string} [key] */
    tool(name, icon, on, run, key) {
        return html`<button type="button" class="tool ${icon}" title=${tip(name, key)} aria-label=${name} ?disabled=${!on}
            @mousedown=${keepFocus} @click=${run}>${symbol(icon)}</button>`;
    }

    render() {
        const {client} = this;
        if (!client) return nothing;
        const s = client.session;
        const idle = !s.connecting && !s.running && !s.ended;
        const {editing, open, from, places} = this;
        const {detached} = places;
        // Edited, it's in the box.
        const host = [!editing && places.remote ? places.host : "", detached ? `${detached} detached` : ""].filter(Boolean).join(" · ");
        // Here, a shell starts at once.
        const busy = s.away || s.connecting && places.remote;
        return html`
            ${windowButtons(this.frame, "left")}
            ${this.tool("Back", "back", idle && s.back, () => s.move(true), keyFor("previousDir"))}
            ${this.tool("Forward", "forward", idle && s.forward, () => s.move(false), keyFor("nextDir"))}
            ${this.tool("Home", "home", idle && s.dir !== s.home, () => s.goTo("~"))}
            <button type="button" class="tool new" title=${tip("New tab", keyFor("newTab"))} aria-label="New tab"
                @mousedown=${keepFocus} @click=${() => this.on.newTab()} @contextmenu=${(/** @type {MouseEvent} */ e) => {
                    e.preventDefault();
                    this.on.newMenu(e);
                }}>${symbol("new-tab")}</button>
            <div class="address ${this.editing ? "editing" : ""}">
                <button type="button" class="host" title=${busy ? s.connectingWhy : s.lost ? s.lostWhy : tip("Sessions and hosts")} aria-label=${`Sessions and hosts ${host}`} aria-busy=${String(busy)}
                    aria-haspopup="listbox" aria-expanded=${String(open && from === "host")} @mousedown=${keepFocus} @click=${() => this.toggle("host")}>${busy ? ring : symbol(s.lost ? "disconnected" : "host")}${host}</button>
                <input type="text" role="combobox" aria-label="Address" aria-expanded=${String(open)} aria-controls="offered"
                    aria-activedescendant=${this.at < 0 ? nothing : `offered-${this.at}`} title=${editing ? nothing : s.dir}
                    autocomplete="off" autocapitalize="off" spellcheck="false"
                    @focus=${this.focused} @blur=${this.blurred} @input=${this.changed} @keydown=${this.key}
                    @mouseup=${() => this.clicked && this.input.selectionStart === this.input.selectionEnd && this.select()}
                    @mousedown=${() => (this.clicked = !this.editing)}>
                <span class="states" @mousedown=${keepFocus}>
                    ${client.modes.map((m) => html`<span>${m}</span>`)}
                    ${s.status.map((st) => html`<span class=${st.icon === "vcs" ? "vcs" : ""} title=${st.name}>${st.icon === "vcs" ? symbol("vcs") : nothing}${st.text}</span>`)}
                </span>
                <button type="button" class="chevron" tabindex="-1" aria-label="Recent folders" title=${tip("Recent folders")}
                    @mousedown=${keepFocus} @click=${() => this.toggle("path")}>${symbol("chevron")}</button>
                ${this.shown.length ? html`<div class="offered" id="offered" role="listbox" aria-label="Places to go" @mousedown=${keepFocus}>
                    ${this.shown.map((c, i) => html`
                        ${c.group !== this.shown[i - 1]?.group ? html`<div class="group" role="presentation">${c.group}</div>` : nothing}
                        <div class="choice" role="option" id=${`offered-${i}`} aria-selected=${String(i === this.at)} aria-disabled=${String(!c.run)}
                            @click=${() => this.choose(c)}>${choiceParts(c)}</div>`)}
                </div>` : nothing}
            </div>
            <button type="button" class="tool more" title="Menu" aria-label="Menu" aria-haspopup="menu" .popoverTargetElement=${this.menu}
                @mousedown=${keepFocus}>${symbol("more")}</button>
            ${windowButtons(this.frame, "right")}`;
    }
}

/**
 * What folders have in common, if that's more than was typed.
 * @param {string[]} folders
 * @param {string} typed
 */
function common(folders, typed) {
    let same = folders[0];
    for (const f of folders) while (!f.startsWith(same)) same = same.slice(0, -1);
    return same.length > typed.length ? same : typed;
}

customElements.define("rag-nav", NavElement);
