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
 * After the folder is what the tab shows of it, if that's one of several: a
 * conversation. In any tab, a space after a folder, or in place of it, goes in there as
 * well, to search the folder's conversations, by what's said in them too ("within"). What's
 * typed for a folder finds them only by their names, and from the host, on any.
 * At its end is the shell's state worth showing (the repo's branch, say), and a
 * star, which saves a shortcut to it.
 *
 * @typedef {import("./places.js").Choice} Choice
 */
import {LitElement, html, nothing} from "lit";
import {findConversations} from "./app.js";
import {keyFor} from "./app-keymap.js";
import {keepFocus, toolButton} from "../ui/buttons.js";
import {ChoiceList, hasWords, matching} from "../ui/choices.js";
import {ring, symbol} from "../ui/icons.js";
import {menuKey} from "../ui/keys.js";
import {conventions, tip} from "../ui/platform.js";
import {settings, trying} from "./settings-file.js";
import {inputIcon} from "../console/shell-icons.js";
import {addShortcut, onlyGoes, shortcutTo} from "./shortcuts.js";
import {absolute} from "../console/recognize.js";
import {statePart} from "./status.js";
import {newTabButton, sessionsButton} from "./tabbar.js";
import {windowButtons} from "./title-bar.js";

/** How many of the folders used lately are offered: on the host, or before the other hosts. */
const RECENT = {path: 5, host: 5, named: 10};
/** And of the folder's conversations, with those. */
const CONVERSATIONS = 3;
/** How long after a key what's typed is searched for, in ms: another may well be next. */
const PAUSE = 120;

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
     * @param {import("./sidebar.js").SessionsElement} sessions the list of them
     * @param {import("../ui/picker.js").PickerElement} ports and of the host's that are forwarded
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
        /** The folder whose conversations it's within, home as ~. */
        this.scope = "";
        /** @type {import("./app-protocol").FoundConversation[] | null} those that have what's typed said in them, once they've been searched */
        this.found = null;
        this.searching = new AbortController();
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
        this.fitted.observe(/** @type {HTMLElement} */ (this.querySelector(".address"))); // not the input, which may fit what it shows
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
        if (this.editing) return;
        const fits = (/** @type {string} */ s) => {
            if (input.value !== s) input.value = s;
            /** @type {HTMLElement} */ (input.parentElement).dataset.shown = s; // which the style sheet makes it as wide as
            const all = input.scrollWidth <= input.clientWidth + 1; // both are rounded, WebKit's away from each other
            input.style.textOverflow = all ? "clip" : "";
            return all;
        };
        const parts = path.split("/");
        let shown = path;
        for (let i = 2; !fits(shown) && i < parts.length; i++) shown = [parts[0], "…", ...parts.slice(i)].join("/");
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

    /** @param {"path" | "host" | "within"} from @param {string} [scope] if it's within another folder */
    begin(from, scope = this.path) {
        this.editing = true;
        this.from = from;
        this.scope = scope;
        this.open = false;
        this.typed = null;
        this.stopSearching();
        this.known = Promise.resolve();
        const within = this.tab?.within;
        this.input.value = from !== "within" ? this.prefix + this.path : scope === this.path && within ? within.name : "";
        within?.list();
        this.places.listHosts();
        this.places.listFolders();
        void this.places.refreshConversations(from === "within" ? scope : "");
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
        this.stopSearching();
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
        if (from === "within") return typed ? this.searched(typed.path) : this.conversations();
        /** @returns {(path: string) => Choice} */
        const folder = (/** @type {string} */ group) => (path) => ({group, text: path, folder: path, opens: this.tab?.goesIn, run: () => this.go(path)});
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
        const recent = this.recent(path).filter((c) => !paths.some((p) => [p, `${this.path}/${p}`].includes(c.text))).slice(0, RECENT.named);
        const shortcuts = places.shortcutChoices().filter((_, i) => named(settings.shortcuts[i], path));
        const others = path.includes("/") ? [] : places.conversationsNamed(path, this.path, from === "host").slice(0, RECENT.named);
        const goTo = folder(`Go to folder${places.host && ` on ${places.host}`}`), go = paths.map(goTo);
        // With nothing it could be, the shell says there's no such folder.
        if (!others.length && !go.length && !hosts.length && !recent.length && !shortcuts.length) go.push({...goTo(path), folder: undefined});
        // A name is more likely of one saved, or used lately, unless it's a folder here; a path is what it says.
        const known = [...shortcuts, ...recent];
        return there || path.includes("/") ? [...go, ...known, ...others, ...hosts] : [...known, ...go, ...others, ...hosts];
    }

    /** The conversations in the folder; and how to get to others. @param {number} [most] @returns {Choice[]} */
    conversations(most) {
        const {tab, places, from, scope} = this, group = `Conversations in ${scope}`;
        const all = places.conversationsThat((c) => c.host === places.at && c.dir === scope).map((c) => places.conversationChoice(c, group, scope));
        if (from !== "within") return all.length ? [...all.slice(0, most), {group, text: "Search conversations…", detail: "Space", run: () => this.search(scope)}] : [];
        // One that's new, and still empty, is another already.
        if (tab?.within && tab.goesIn && scope === this.path) all.push({group, text: "New conversation", run: () => tab.newConversation()});
        return all.length ? all : [{group, text: "No conversations"}];
    }

    /** Those in the folder that have what's typed: in their names, then in what's said. @param {string} typed @returns {Choice[]} */
    searched(typed) {
        const {places, scope, found} = this, group = `Conversations in ${scope}`;
        const all = places.conversationsThat((c) => c.host === places.at && c.dir === scope);
        const said = new Map(found?.map((f) => [f.id, f.text]));
        const named = all.filter((c) => hasWords(c.title, typed));
        const choices = [...named, ...all.filter((c) => said.has(c.id) && !named.includes(c))].map((c) => {
            const text = said.get(c.id);
            return places.conversationChoice(c, group, scope, text ? {text, typed} : undefined);
        });
        return choices.length ? choices : [{group, text: found ? "Nothing found" : "Searching…"}];
    }

    /** Goes in a folder, to search its conversations. @param {string} scope @param {string} [typed] */
    search(scope, typed = "") {
        this.begin("within", scope);
        this.input.value = typed;
        this.input.focus();
        this.openList();
        if (typed) this.changed();
    }

    stopSearching() {
        this.searching.abort();
        this.found = null;
    }

    /** Searches them for what's typed, unless more is meanwhile. @param {string} typed */
    async find(typed) {
        this.stopSearching();
        const {signal} = this.searching = new AbortController();
        await new Promise((done) => setTimeout(done, PAUSE));
        if (signal.aborted) return;
        // Where an agent keeps them may not be known: then there are their names.
        const found = await findConversations(this.places.front().place.host, this.scope, typed, signal).catch(() => []);
        if (signal.aborted) return;
        this.found = found;
        this.requestUpdate();
    }

    /**
     * The folder in what's typed, and what to search its conversations for, if
     * there's a space after one; but it may be in a folder's name.
     * @param {string} text
     * @returns {Promise<{scope: string, typed: string} | null>}
     */
    async scopeIn(text) {
        const {prefix, path, tab} = this;
        if (!tab || !trying("agents") || !text.includes(" ")) return null;
        if (text.startsWith(prefix)) text = text.slice(prefix.length);
        if (text.startsWith(" ")) return {scope: path, typed: text.trim()};
        if ((await tab.folders(text)).length) return null;
        // Before the last space that one's before, as its name may have others.
        for (let at = text.lastIndexOf(" "); at > 0; at = text.lastIndexOf(" ", at - 1)) {
            const dir = text.slice(0, at).replace(/(?<=.)\/+$/, ""); // Tab leaves a slash after it
            if (dir === path || (await tab.folders(dir)).includes(dir)) return {scope: this.full(dir), typed: text.slice(at).trim()};
        }
        return null;
    }

    /** A folder as typed, in full, home as ~. @param {string} dir */
    full(dir) {
        const {tab} = this;
        if (!tab) return dir;
        return tab.short(absolute(dir.replace(/^~(?=\/|$)/, tab.home), tab.dir) ?? dir);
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
            ...host === places.at ? {text: dir, folder: dir, opens: tab.goesIn, run: () => this.goBack(dir)} : places.connect(places.known(host), dir),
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
        this.openList(); // now, as by when it's known, Escape may have closed it
        this.known = (async () => {
            const scoped = this.from === "within" ? null : await this.scopeIn(text);
            if (!this.editing || this.input.value !== text) return; // more has been typed since
            if (scoped) return this.search(scoped.scope, scoped.typed);
            const {host, path, here} = this.parse(text);
            const folders = path && !host && this.from !== "within" ? await this.tab?.folders(path) ?? [] : [];
            if (!this.editing || this.input.value !== text) return;
            this.typed = host || path ? {host, path, here, folders} : null;
            this.list.forget();
            this.requestUpdate();
            if (this.from !== "within") return;
            if (path) await this.find(path);
            else this.stopSearching();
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
        } else if (e.key === "Tab" && !e.shiftKey && (this.typed || this.open && (this.from === "path" || this.list.moved))) this.complete();
        else if (e.key === "Tab" && e.shiftKey && this.open && this.from === "path") this.goUp();
        else if (e.key === "Backspace" && this.from === "within" && !this.input.selectionEnd) {
            this.edit("path");
            this.openList();
        } else if (e.key === " " && this.open && this.list.moved && this.list.selected?.folder && trying("agents")) this.search(this.full(this.list.selected.folder));
        else if (e.key === "Delete" && e.shiftKey && this.open && this.list.selected?.close) this.list.selected.close.run(); // as in a browser's
        else return;
        e.preventDefault();
    }

    /**
     * Does what the row selected says; with the list closed, what the first
     * would. Until something's typed or selected, there's nowhere to go.
     */
    /** @returns {Promise<void>} */
    async enter() {
        const text = this.input.value, {from} = this;
        await this.known;
        await this.updateComplete;
        if (this.from !== from) return this.enter(); // it was for a search, as it turned out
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
        if (path !== this.path) this.tab?.goTo(path.length > 1 ? path.replace(/\/+$/, "") || "/" : path);
    }

    render() {
        const {tab} = this;
        if (!tab) return nothing;
        const {editing, open, from, places} = this;
        const host = editing || !places.elsewhere ? "" : places.host; // edited, it's in the box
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
                ${editing && from === "within" ? html`<span class="scope"><span>${this.scope}</span>${inputIcon}</span>` : nothing}
                <span class="path"><input type="text" role="combobox" aria-label="Address" placeholder=${editing && from === "within" ? "Search conversations" : nothing} aria-expanded=${String(open)} aria-controls="offered"
                    aria-activedescendant=${this.list.active} title=${editing ? nothing : tab.dir}
                    autocomplete="off" autocapitalize="off" spellcheck="false"
                    @focus=${this.focused} @blur=${this.blurred} @input=${this.changed} @keydown=${this.key}
                    @mouseup=${() => this.clicked && this.input.selectionStart === this.input.selectionEnd && this.select()}
                    @mousedown=${() => (this.clicked = !this.editing)}></span>
                ${within ? html`<button type="button" class="within" title=${within.name} aria-label=${`Conversation ${within.name}`} aria-haspopup="listbox"
                    @click=${() => this.toggle("within")}>${inputIcon}<span>${within.name}</span></button><span class="rest" @click=${() => this.edit("path")}></span>` : nothing}
                <span class="states">
                    ${tab.shown.map(statePart)}
                </span>
                ${canStar(tab) ? html`<button type="button" class=${starred ? "star starred" : "star"} tabindex="-1" aria-label="Shortcut" aria-pressed=${String(Boolean(starred))}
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
    let same = folders[0] ?? "";
    for (const f of folders) while (!f.startsWith(same)) same = same.slice(0, -1);
    return same.length > typed.length ? same : typed;
}

customElements.define("rag-navbar", NavbarElement);
