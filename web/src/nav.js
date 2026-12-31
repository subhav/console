/**
 * <rag-nav>: the bar about the tab in front, under the tabs, or in the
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
 * After the folder is what the tab shows of it, if that's one of several: a
 * conversation. It has a list of the others. In any tab, conversations are found by their
 * names, too, with no agent to ask (Places.conversationChoices).
 * At its end is the shell's state worth showing (the repo's branch, say), and a
 * star, which saves a shortcut to it.
 *
 * @typedef {import("./choices.js").Choice} Choice
 */
import {LitElement, html, nothing} from "lit";
import {keepFocus, newTabButton, portsButton, sessionsButton, toolButton} from "./buttons.js";
import {ChoiceList, matching} from "./choices.js";
import {inputIcon, ring, stateIcon, symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {menuKey} from "./keys.js";
import {conventions, tip} from "./platform.js";
import {settings, trying} from "./settings-file.js";
import {addShortcut, onlyGoes, shortcutTo} from "./shortcuts.js";
import {windowButtons} from "./title-bar.js";

/** How many of the folders used lately are offered: on the host, or before the other hosts. */
const RECENT = {path: 10, host: 5};
/** And of the folder's conversations, with those. */
const CONVERSATIONS = 5;

const canvas = document.createElement("canvas").getContext("2d");

export class NavElement extends LitElement {
    /**
     * @param {import("./menu.js").MenuElement} menu the window's
     * @param {import("./places.js").Places} places where one can go from it
     * @param {import("./sidebar.js").SessionsElement} sessions the list of them
     * @param {import("./picker.js").PickerElement} ports and of the host's that are forwarded
     * @param {object} on
     * @param {() => void} on.find
     * @param {() => void} on.star
     * @param {() => void} on.host shows what there is to set of the host
     * @param {() => void} on.newTab
     * @param {(e: MouseEvent) => void} on.newMenu
     * @param {import("./window.js").Frame} [frame] if the page draws the title bar
     */
    constructor(menu, places, sessions, ports, on, frame) {
        super();
        this.menu = menu;
        this.sessions = sessions;
        this.ports = ports;
        this.on = on;
        this.frame = frame;
        /** @type {import("./tab.js").Tab | null} the one in front */
        this.tab = null;
        this.places = places;
        this.editing = false;
        /** Whether the press on the box is what began that: its click selects all. */
        this.clicked = false;
        /** @type {"path" | "host" | "within"} which part of it that began from */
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
        return this.tab?.short(this.tab.dir) ?? "";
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
        const wide = (/** @type {string} */ s) => canvas.measureText(s).width;
        const padding = parseFloat(style.paddingLeft) + parseFloat(style.paddingRight);
        // With something after it, it's only as wide as it needs to be.
        input.style.flex = this.tab?.within ? `0 1 ${Math.ceil(wide(path) + padding)}px` : "";
        const room = input.clientWidth - padding;
        const fits = (/** @type {string} */ s) => wide(s) <= room;
        const parts = path.split("/");
        let shown = path;
        for (let i = 2; i < parts.length && !fits(shown); i++) shown = [parts[0], "…", ...parts.slice(i)].join("/");
        if (input.value !== shown) input.value = shown;
    }

    /**
     * Edits the address, from its path, or its host; or finds another conversation.
     * @param {"path" | "host" | "within"} from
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

    /** @param {"path" | "host" | "within"} from */
    begin(from) {
        this.editing = true;
        this.from = from;
        this.open = false;
        this.typed = null;
        this.known = Promise.resolve();
        this.input.style.flex = "";
        const within = this.tab?.within;
        this.input.value = from === "within" && within ? within.name : this.prefix + this.path;
        within?.list();
        this.places.listHosts();
        this.places.listFolders();
        this.places.listConversations();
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
        this.tab?.focus();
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
        const {typed, places, from} = this;
        if (from === "within") return typed ? places.conversationChoices(this.path, typed.path) : this.conversations();
        /** @returns {(path: string) => Choice} */
        const folder = (/** @type {string} */ group) => (path) => ({group, text: path, opens: this.tab?.goesIn, run: () => this.go(path)});
        if (!typed) {
            const recent = [...places.shortcutChoices(from === "host"), ...this.recent().slice(0, RECENT[from])];
            if (from === "path") return [...recent, ...this.conversations(CONVERSATIONS)];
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
        const others = path.includes("/") ? [] : places.conversationChoices(this.path, path).slice(0, RECENT.path);
        // With nothing it could be, the shell says there's no such folder.
        if (!others.length && !paths.length && !hosts.length && !recent.length && !shortcuts.length) paths.push(path);
        const go = paths.map(folder(`Go to folder${places.host && ` on ${places.host}`}`));
        // A name is more likely of one saved, or used lately, unless it's a folder here; a path is what it says.
        const known = [...shortcuts, ...recent];
        return there || path.includes("/") ? [...go, ...known, ...others, ...hosts] : [...known, ...go, ...others, ...hosts];
    }

    /** The conversations in the folder; and another. @param {number} [most] @returns {Choice[]} */
    conversations(most) {
        const {tab, places, path} = this;
        if (!tab || !trying("agents")) return [];
        const others = places.conversationChoices(path).slice(0, most);
        // One that's new, and still empty, is another already.
        const another = !tab.within || tab.goesIn ? [{
            group: `Conversations in ${path}`, text: tab.within ? "New conversation" : "Look for more", opens: "new tab", run: () => tab.newConversation(),
        }] : [];
        return [...others, ...another];
    }

    /**
     * The folders commands were run in lately, the last first, after what the
     * tab has to offer; from the host's button, on any host.
     * @param {string} [typed] what their name begins with; or that and folders it's in
     * @returns {Choice[]}
     */
    recent(typed = "") {
        const {tab, places, path} = this;
        if (!tab) return [];
        const here = (/** @type {string} */ dir) => ({host: places.at, dir});
        const all = [...tab.ownDirs.filter(Boolean).map((d) => here(tab.short(d))), ...places.folders, here("~")]
            .filter(({host, dir}) => host === places.at ? dir !== path : this.from === "host")
            .filter(({host, dir}) => !settings.shortcuts.some((s) => (s.host ?? "") === host && s.folder === dir && onlyGoes(s))) // it's there as that
            .filter(({dir}) => endsIn(dir, typed));
        const once = new Map(all.map((f) => [`${f.host}:${f.dir}`, f]));
        return [...once.values()].map(({host, dir}) => ({
            ...host === places.at ? {text: dir, opens: tab.goesIn, run: () => this.goBack(dir)} : places.connect(places.known(host), dir),
            group: "Recent folders",
            star: {name: tip("Add shortcut"), run: () => void addShortcut(host, dir).catch((e) => tab.owner.toast.show(e.message))},
            ...places.folders.some((f) => f.host === host && f.dir === dir) ? {close: {name: tip("Remove", menuKey("Shift-Delete")), run: () => places.forgetFolder(dir, host)}} : {},
        }));
    }

    /** Goes to a folder used lately, which may be gone since. @param {string} dir */
    async goBack(dir) {
        const {tab, places} = this;
        this.go(dir); // the shell says so
        if (!await tab?.hasFolder(dir)) places.forgetFolder(dir);
    }

    /**
     * The host and path typed: a host, if it's another, is before a colon.
     * Without one, it may be either, unless it's here: a path after this
     * host's own name, or if that has none, where one was.
     * @param {string} text
     */
    parse(text) {
        text = text.trim();
        if (this.from === "within") return {host: "", path: text, here: true};
        const {prefix} = this;
        if (prefix && text.startsWith(prefix)) return {host: "", path: text.slice(prefix.length), here: true};
        const [, host = "", path = text] = /^([^\s/:~-][^\s/:]*):(.*)$/.exec(text) ?? [];
        return {host, path, here: !prefix && this.from === "path"};
    }

    /** Lists what the text typed so far may mean. */
    changed() {
        const text = this.input.value;
        this.list.moved = false;
        this.known = (async () => {
            const {host, path, here} = this.parse(text);
            const folders = path && !host ? await this.tab?.folders(path) ?? [] : [];
            if (!this.editing || this.input.value !== text) return; // more has been typed since
            this.typed = host || path ? {host, path, here, folders} : null;
            this.list.forget();
            this.openList();
        })();
    }

    /**
     * Opens the list from a part, or puts it away.
     * @param {"path" | "host" | "within"} from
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
        } else if (e.key === "Tab" && !e.shiftKey && this.typed) this.complete();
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

    /** As a shell completes: the folder the user selected, or the only one, or all they have in common. */
    async complete() {
        await this.known;
        const {input, typed, list, prefix} = this;
        if (!typed?.folders.length) return;
        const {path, folders} = typed;
        const selected = list.moved && list.selected?.text || "";
        const one = folders.includes(selected) ? selected : folders.length === 1 ? folders[0] : "";
        input.value = (input.value.startsWith(prefix) ? prefix : "") + (one ? `${one}/` : common(folders, path));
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
        if (path !== this.path) this.tab?.goTo(path.length > 1 ? path.replace(/\/+$/, "") || "/" : path);
    }

    render() {
        const {tab} = this;
        if (!tab) return nothing;
        const {editing, open, from, places} = this;
        const host = editing || !places.remote ? "" : places.host; // edited, it's in the box
        const shown = host && places.shortHost, within = !editing && tab.within;
        const busy = tab.reach === "busy", lost = tab.reach === "lost";
        const starred = shortcutTo(places.at, this.path), color = settings.hostColors[places.at];
        const newTab = newTabButton(this.on.newTab, this.on.newMenu);
        return html`
            <span class="start">
                ${windowButtons(this.frame, "left")}
                ${sessionsButton(this.places, this.sessions)}
                ${conventions.newTabAtEnd ? nothing : newTab}
            </span>
            <div class="address ${this.editing ? "editing" : ""}">
                <button type="button" class="host" title=${busy || lost ? tab.why : (shown === host ? "" : `${host}\n`) + tip("Connect to another host")} aria-label=${`Host ${host}`} aria-busy=${String(busy)}
                    aria-haspopup="listbox" aria-expanded=${String(open && from === "host")} data-hue=${color ?? nothing}
                    @click=${() => this.toggle("host")} @contextmenu=${(/** @type {Event} */ e) => {
                        e.preventDefault();
                        this.on.host();
                    }}>${busy ? ring : symbol(lost ? "disconnected" : "host")}${shown}</button>
                <input type="text" role="combobox" aria-label="Address" aria-expanded=${String(open)} aria-controls="offered"
                    aria-activedescendant=${this.list.active} title=${editing ? nothing : tab.dir}
                    autocomplete="off" autocapitalize="off" spellcheck="false"
                    @focus=${this.focused} @blur=${this.blurred} @input=${this.changed} @keydown=${this.key}
                    @mouseup=${() => this.clicked && this.input.selectionStart === this.input.selectionEnd && this.select()}
                    @mousedown=${() => (this.clicked = !this.editing)}>
                ${within ? html`<button type="button" class="within" title=${within.name} aria-label=${`Conversation ${within.name}`} aria-haspopup="listbox"
                    @click=${() => this.toggle("within")}>${inputIcon}<span>${within.name}</span></button><span class="rest" @click=${() => this.edit("path")}></span>` : nothing}
                <span class="states">
                    ${tab.shown.map((st) => html`<span class=${st.icon === "vcs" ? "vcs" : ""} title=${st.name ?? nothing}>${stateIcon(st)}${st.text}</span>`)}
                </span>
                ${canStar(tab) ? html`<button type="button" class=${starred ? "star starred" : "star"} tabindex="-1" aria-label="Shortcut" aria-pressed=${String(Boolean(starred))}
                    title=${tip(starred ? "Edit shortcut" : "Add shortcut")} @click=${this.on.star}>${symbol(starred ? "starred" : "star")}</button>` : nothing}
                <button type="button" class="chevron" tabindex="-1" aria-label="Recent folders" title=${tip("Recent folders")}
                    @click=${() => this.toggle("path")}>${symbol("chevron")}</button>
                ${this.list.shown.length ? html`<div class="offered" id="offered" role="listbox" aria-label="Suggestions">${this.list.rows()}</div>` : nothing}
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

/** Whether a tab is somewhere a shell can start: a conversation with an agent isn't. @param {import("./tab.js").Tab} tab */
export const canStar = (tab) => Boolean(tab.dir) && !tab.place.agent;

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
    let same = folders[0];
    for (const f of folders) while (!f.startsWith(same)) same = same.slice(0, -1);
    return same.length > typed.length ? same : typed;
}

customElements.define("rag-nav", NavElement);
