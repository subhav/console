/**
 * <rag-navbar>: the bar about the tab in front, under the tabs, or in the
 * window's title bar with them under it, as the platform's style sheet has
 * it: the host's sessions, and a new tab, if those aren't by the tabs; its
 * address; the ports forwarded from the host, while there are any; what
 * finds text in it; and the window's menu.
 *
 * The address is the host, if it's not the user's machine, and the folder
 * commands run in. The host is shown without its domain. It's edited as one, "devbox:~/src": from the folder, that
 * much is selected, to go to another, which runs no command; from the host's
 * button, all of it, to go to another host, in a window of its own. Before
 * anything's typed, the one offers the shortcuts on the host, and folders there that
 * commands were run in lately, and the other, those on any host, then the hosts there are
 * (places.js). What's typed may be
 * either, so each row says what it does; the first is what Enter does.
 * At its end is the shell's state worth showing (the repo's branch, say), and a
 * star, which saves a shortcut to it.
 *
 * @typedef {import("./places.js").Choice} Choice
 */
import {LitElement, html, nothing} from "lit";
import {keyFor} from "./app-keymap.js";
import {keepFocus, toolButton} from "../ui/buttons.js";
import {ChoiceList, matching} from "../ui/choices.js";
import {ring, symbol} from "../ui/icons.js";
import {menuKey} from "../ui/keys.js";
import {conventions, tip} from "../ui/platform.js";
import {absolute} from "../console/recognize.js";
import {settings, statusIn} from "./settings-file.js";
import {stateIcon} from "../console/shell-icons.js";
import {addShortcut, onlyGoes, shortcutTo} from "./shortcuts.js";
import {newTabButton, sessionsButton} from "./tabbar.js";
import {windowButtons} from "./title-bar.js";

/** How many of the folders used lately are offered: on the host, or before the other hosts. */
const RECENT = {path: 10, host: 5};

const canvas = document.createElement("canvas").getContext("2d");

/**
 * Lists the host's ports that are forwarded.
 * @param {import("./places.js").Places} places
 * @param {import("../ui/picker.js").PickerElement} list
 */
function portsButton(places, list) {
    const ports = new Intl.ListFormat("en").format(places.ports.map((p) => String(p.there)));
    const name = `Forwarding ${places.ports.length > 1 ? "ports" : "port"} ${ports} from ${places.host}`;
    return toolButton({icon: "ports", name, title: name, opens: list, run: (e) => {
        places.listPorts();
        list.under(/** @type {HTMLElement} */ (e.currentTarget));
    }});
}

export class NavbarElement extends LitElement {
    /**
     * @param {import("../ui/menu.js").MenuElement} menu the window's
     * @param {import("./places.js").Places} places where one can go from it
     * @param {import("../ui/picker.js").PickerElement} sessions the list of them
     * @param {import("../ui/picker.js").PickerElement} ports and of the host's that are forwarded
     * @param {object} on
     * @param {() => void} on.find
     * @param {() => void} on.star
     * @param {() => void} on.host shows what there is to set of the host
     * @param {() => void} on.newTab
     * @param {(e: MouseEvent) => void} on.newMenu
     * @param {(path: string) => void} on.goTo has the shell go to a folder
     * @param {(text: string) => void} on.note
     * @param {import("./window.js").Frame} [frame] if the page draws the title bar
     */
    constructor(menu, places, sessions, ports, on, frame) {
        super();
        this.menu = menu;
        this.sessions = sessions;
        this.ports = ports;
        this.on = on;
        this.frame = frame;
        /** @type {import("../console/client.js").Client | null} the console in front */
        this.client = null;
        this.places = places;
        this.editing = false;
        /** Whether the press on the box is what began that: its click selects all. */
        this.clicked = false;
        /** @type {"path" | "host"} which part of it that began from */
        this.from = "path";
        this.open = false;
        /**
         * What's typed, once the shell has said which folders it may go on
         * to; null until something is.
         * @type {{host: string, path: string, here: boolean, folders: string[]} | null}
         */
        this.typed = null;
        /** @type {Promise<void>} when typed is what's in the box */
        this.known = Promise.resolve();
        /** @type {ChoiceList<Choice>} */
        this.list = new ChoiceList(this, "offered", (c) => this.choose(c));
        this.fitted = new ResizeObserver(() => this.fit());
        this.addEventListener("mousedown", keepFocus);
    }

    createRenderRoot() {
        return this;
    }

    get input() {
        return /** @type {HTMLInputElement} */ (this.querySelector("input"));
    }

    get session() {
        return /** @type {import("../console/client.js").Client} */ (this.client).session;
    }

    /** What a shortcut's box is under. */
    get star() {
        return /** @type {HTMLElement} */ (this.querySelector(".address > .star"));
    }

    /** And the host's. */
    get host() {
        return /** @type {HTMLElement} */ (this.querySelector(".host"));
    }

    firstUpdated() {
        this.menu.under(/** @type {HTMLElement} */ (this.querySelector(".more")));
        this.fitted.observe(this.input);
    }

    /** Lists what's offered: none is selected till something's typed. */
    willUpdate() {
        this.list.list(this.open ? this.choices() : [], Boolean(this.typed));
    }

    updated() {
        this.fit();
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

    /** Edits the folder, with its list; or if that's what it does, with nothing typed yet, all of it, listing the hosts too. */
    editNext() {
        this.edit(this.editing && this.from === "path" && !this.typed ? "host" : "path");
        this.openList();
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
        this.places.listFolders();
        this.requestUpdate();
    }

    /** Selects what typing replaces: the folder, or from the host, all of it, as another host has other folders. */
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

    openList() {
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
        const folder = (/** @type {string} */ group) => (path) => ({group, text: path, folder: path, run: () => this.go(path)});
        if (!typed) {
            const recent = [...places.shortcutChoices(this.from === "host"), ...this.recent().slice(0, RECENT[this.from])];
            if (this.from === "path") return recent;
            const hosts = places.hostChoices();
            return [...recent, ...hosts.length ? hosts : [{group: "Connect to", text: "Enter a host name"}]];
        }
        const {host, path, here, folders} = typed;
        if (host) return places.named(host).map((h) => places.connect(h, path));
        // A folder that's there, or as good as said to be: "src/", "..".
        const there = folders.includes(path) || /(^|\/)\.{0,2}$/.test(path);
        const paths = [...there ? [path] : [], ...folders.filter((f) => f !== path)];
        const hosts = here ? [] : matching(places.hostChoices(path), path);
        const recent = this.recent(path).filter((c) => !paths.some((p) => [p, `${this.path}/${p}`].includes(c.text))).slice(0, RECENT.path);
        const shortcuts = places.shortcutChoices().filter((_, i) => named(settings.shortcuts[i], path));
        const goTo = folder(`Go to folder${places.host && ` on ${places.host}`}`), go = paths.map(goTo);
        // With nothing it could be, the shell says there's no such folder.
        if (!go.length && !hosts.length && !recent.length && !shortcuts.length) go.push({...goTo(path), folder: undefined});
        // A name is more likely of one saved, or used lately, unless it's a folder here; a path is what it says.
        const known = [...shortcuts, ...recent];
        return there || path.includes("/") ? [...go, ...known, ...hosts] : [...known, ...go, ...hosts];
    }

    /** A folder as typed, in full, home as ~. @param {string} dir */
    full(dir) {
        const {session} = this;
        return session.short(absolute(dir.replace(/^~(?=\/|$)/, session.home), session.dir) ?? dir);
    }

    /**
     * The folders commands were run in lately, the last first, after the repo's
     * top one; from the host's button, on any host.
     * @param {string} [typed] what their name begins with; or that and folders it's in
     * @returns {Choice[]}
     */
    recent(typed = "") {
        const {session, places, path} = this;
        const here = (/** @type {string} */ dir) => ({host: places.at, dir});
        const all = [...session.root ? [here(session.short(session.root))] : [], ...places.folders, here("~")]
            .filter(({host, dir}) => host === places.at ? dir !== path : this.from === "host")
            .filter(({host, dir}) => !settings.shortcuts.some((s) => (s.host ?? "") === host && s.folder === dir && onlyGoes(s))) // it's there as that
            .filter(({dir}) => endsIn(dir, typed));
        const once = new Map(all.map((f) => [`${f.host}:${f.dir}`, f]));
        return [...once.values()].map(({host, dir}) => ({
            ...host === places.at ? {text: dir, folder: dir, run: () => this.goBack(dir)} : places.connect(places.known(host), dir),
            group: "Recent folders",
            star: {name: tip("Add shortcut"), run: () => void addShortcut(host, dir).catch((e) => this.on.note(e.message))},
            ...places.folders.some((f) => f.host === host && f.dir === dir) ? {close: {name: tip("Remove", menuKey("Shift-Delete")), run: () => places.forgetFolder(dir, host)}} : {},
        }));
    }

    /** Goes to a folder used lately, which may be gone since. @param {string} dir */
    async goBack(dir) {
        const {session, places} = this;
        this.go(dir); // the shell says so
        if (!await session.hasFolder(dir)) places.forgetFolder(dir);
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

    /** Lists what the text typed so far may mean. */
    changed() {
        const text = this.input.value;
        this.list.moved = false;
        this.openList(); // now, as by when it's known, Escape may have closed it
        this.known = (async () => {
            const {host, path, here} = this.parse(text);
            const folders = path && !host ? await this.session.folders(path) : [];
            if (!this.editing || this.input.value !== text) return; // more has been typed since
            this.typed = host || path ? {host, path, here, folders} : null;
            this.list.forget();
            this.requestUpdate();
        })();
    }

    /**
     * Opens the list from a part, or puts it away.
     * @param {"path" | "host"} from
     */
    toggle(from) {
        if (this.open && this.from === from && !this.typed) return this.close();
        this.edit(from);
        this.openList();
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.isComposing || e.ctrlKey || e.metaKey || e.altKey) return;
        if (e.key === "Enter") this.enter();
        else if (e.key === "Escape") {
            if (this.open) this.close();
            else this.leave();
        } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            if (this.open) this.list.move(e.key === "ArrowDown" ? 1 : -1);
            else this.openList();
        } else if (e.key === "Tab" && !e.shiftKey && (this.typed || this.open && (this.from === "path" || this.list.moved))) this.complete();
        else if (e.key === "Tab" && e.shiftKey && this.open && this.from === "path") this.goUp();
        else if (e.key === "Delete" && e.shiftKey && this.open && this.list.selected?.close) this.list.selected.close.run(); // as in a browser's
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
        const choice = this.open ? this.list.selected : this.typed ? this.choices().find((c) => c.run) : undefined;
        if (choice) this.choose(choice);
        else this.leave();
    }

    /**
     * As a shell completes: the folder the user selected, or the only one, or all
     * they have in common. If that's no more than there is, it goes in the one
     * that's highlighted, as "web" is, though there's a "web-old"; or if it's in
     * that, on to the next.
     */
    async complete() {
        await this.known;
        await this.updateComplete;
        if (!this.editing) return;
        const {input, typed, list, prefix} = this;
        const path = typed?.path ?? this.path, folders = typed?.folders ?? [], row = list.selected?.folder;
        const one = list.moved && row || folders.length === 1 && folders[0], shared = common(folders, path);
        const to = one || shared === path && (typed ? row : path);
        const text = to ? to.replace(/\/?$/, "/") : shared;
        if (text === path) return list.move(1);
        input.value = (typed && !input.value.startsWith(prefix) ? "" : prefix) + text;
        this.changed();
    }

    /** The other way: to the folder that what's typed is in. */
    goUp() {
        const {input, prefix} = this, {host, path} = this.parse(input.value);
        if (host) return;
        input.value = (input.value.startsWith(prefix) ? prefix : "") + this.full(`${path || this.path}/..`).replace(/\/?$/, "/");
        this.changed();
    }

    /** @param {Choice} choice */
    choose(choice) {
        if (!choice.run) return;
        this.leave();
        choice.run();
    }

    /** Goes to a folder, as typed. @param {string} path */
    go(path) {
        if (path !== this.path) this.on.goTo(path.length > 1 ? path.replace(/\/+$/, "") || "/" : path);
    }

    render() {
        const {client} = this;
        if (!client) return nothing;
        const s = client.session;
        const {editing, open, from, places} = this;
        const host = editing || !places.elsewhere ? "" : places.host; // edited, it's in the box
        const shown = host && places.shortHost;
        // Here, a shell starts at once.
        const busy = s.state.is === "away" || s.state.is === "starting" && places.remote;
        const lost = s.state.is === "lost";
        const starred = shortcutTo(places.at, this.path), color = settings.hostColors[places.at];
        const newTab = newTabButton(this.on.newTab, this.on.newMenu);
        return html`
            ${windowButtons(this.frame, "left")}
            ${sessionsButton(this.places, this.sessions)}
            ${conventions.newTabAtEnd ? nothing : newTab}
            <div class="address ${this.editing ? "editing" : ""}">
                <button type="button" class="host" title=${busy || lost ? s.why : (shown === host ? "" : `${host}\n`) + tip("Connect to another host")} aria-label=${`Host ${host}`} aria-busy=${String(busy)}
                    aria-haspopup="listbox" aria-expanded=${String(open && from === "host")} data-hue=${color ?? nothing}
                    @click=${() => this.toggle("host")} @contextmenu=${(/** @type {Event} */ e) => {
                        e.preventDefault();
                        this.on.host();
                    }}>${busy ? ring : symbol(lost ? "disconnected" : "host")}${shown}</button>
                <input type="text" role="combobox" aria-label="Address" aria-expanded=${String(open)} aria-controls="offered"
                    aria-activedescendant=${this.list.active} title=${editing ? nothing : s.dir}
                    autocomplete="off" autocapitalize="off" spellcheck="false"
                    @focus=${this.focused} @blur=${this.blurred} @input=${this.changed} @keydown=${this.key}
                    @mouseup=${() => this.clicked && this.input.selectionStart === this.input.selectionEnd && this.select()}
                    @mousedown=${() => (this.clicked = !this.editing)}>
                <span class="states">
                    ${client.modes.map((m) => html`<span>${m}</span>`)}
                    ${s.status.filter((st) => statusIn("bar").includes(st.name)).map((st) => html`<span class=${st.icon === "vcs" ? "vcs" : ""} title=${st.name}>${stateIcon(st)}${st.text}</span>`)}
                </span>
                ${canStar(s) ? html`<button type="button" class=${starred ? "star starred" : "star"} tabindex="-1" aria-label="Shortcut" aria-pressed=${String(Boolean(starred))}
                    title=${tip(starred ? "Edit shortcut" : "Add shortcut")} @click=${this.on.star}>${symbol(starred ? "starred" : "star")}</button>` : nothing}
                <button type="button" class="chevron" tabindex="-1" aria-label="Recent folders" title=${tip("Recent folders")}
                    @click=${() => this.toggle("path")}>${symbol("chevron")}</button>
                ${this.list.shown.length ? html`<div class="float offered" id="offered" role="listbox" aria-label="Suggestions">${this.list.rows()}</div>` : nothing}
            </div>
            ${places.ports.length ? portsButton(places, this.ports) : nothing}
            <span class="tools">
                ${toolButton({icon: "search", name: "Find", title: tip("Find", keyFor("find")), run: this.on.find})}
                ${conventions.newTabAtEnd ? newTab : nothing}
                ${toolButton({icon: "more", name: "Menu", opens: this.menu})}
            </span>
            ${windowButtons(this.frame, "right")}`;
    }
}

/** Whether a session is somewhere, for a shortcut to go to. @param {import("../console/session.js").Session<any>} session */
export const canStar = (session) => Boolean(session.dir);

/** Whether a shortcut is what's typed: its name begins so, or its folder ends in it. @param {import("./settings.js").Shortcut} s @param {string} typed */
const named = (s, typed) => s.name.toLowerCase().startsWith(typed.toLowerCase()) || endsIn(s.folder, typed);

/** Whether a path ends in what's typed, or what that may go on to: "c/we" in "~/src/c/web". @param {string} dir @param {string} typed */
function endsIn(dir, typed) {
    const at = `/${dir}`.toLowerCase().lastIndexOf(`/${typed.toLowerCase()}`);
    return at >= 0 && !dir.slice(at + typed.length).includes("/");
}

/**
 * What folders have in common, if that's more than was typed.
 * @param {string[]} folders
 * @param {string} typed
 */
function common(folders, typed) {
    let same = folders[0] ?? "";
    for (const f of folders) while (!f.startsWith(same)) same = same.slice(0, -1);
    return same.length > typed.length ? same : typed;
}

customElements.define("rag-navbar", NavbarElement);
