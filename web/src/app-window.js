/**
 * The app's window: tabs of consoles, under a strip of them and a bar about
 * the one in front. In a window of the app's own, the one of those that's on
 * top (see platform.js) is its title bar, which the page draws. A browser's
 * app window has one already.
 */
import {beside, material, raise, savePlaces, savedPlaces} from "./app.js";
import {forProgram, isRawInput} from "./console.js";
import {bindings, keyFor} from "./keymap.js";
import {dispatch, matches} from "./keys.js";
import {MenuElement} from "./menu.js";
import {NavElement} from "./nav.js";
import {PickerElement} from "./picker.js";
import {platform} from "./platform.js";
import {TabStripElement} from "./tab-strip.js";
import {Tab} from "./tab.js";
import {ToastElement} from "./toast.js";

/** @typedef {import("./app.js").Place} Place */

/** The edges a window with no frame of its own is sized by. */
const EDGES = ["n", "ne", "e", "se", "s", "sw", "w", "nw"];

export class AppWindow {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        this.win = win;
        /** @type {Tab[]} */
        this.tabs = [];
        /** @type {Tab | undefined} */
        this.front = undefined;
        this.redraw = 0;
        /** The title, and the sessions, the window was last told of. */
        this.title = "";
        this.ids = "";

        this.toast = new ToastElement();
        this.pages = document.createElement("main");
        /** @type {TabStripElement<Tab>} */
        this.strip = new TabStripElement({
            show: (tab) => this.show(tab),
            close: (tab) => this.close(tab),
            new: () => this.newTab(),
            move: (tab, to) => this.move(tab, to),
            moveOut: (tab, x, y) => this.moveOut(tab, (place) => win.dropAt(place, x, y)),
            menu: (tab, e) => {
                this.menuTab = tab;
                this.tabMenu.showAt(e.clientX, e.clientY);
            },
        }, platform.tabsOnTop ? win.frame : undefined);
        /** @type {Tab | undefined} whose menu it is */
        this.menuTab = undefined;
        this.tabMenu = new MenuElement(() => this.menuTab ? this.tabItems(this.menuTab) : []);
        this.menu = new MenuElement(() => this.items());
        this.nav = new NavElement(this.menu, {
            picker: () => this.showPlaces(),
            goToHost: (host, dir) => this.open({host, to: host, dir}),
            newTab: () => this.newTab(),
            note: (text) => this.toast.show(text),
        }, platform.tabsOnTop ? undefined : win.frame);
        this.picker = new PickerElement("Session or host", (typed) => this.front?.places.choices(typed) ?? []);
        win.onShow((id) => {
            const tab = this.showing(id);
            if (tab) this.show(tab);
        });
        win.onTake((place) => this.open(place));
        win.onCommand((command) => this.commands[/** @type {keyof typeof this.commands} */ (command)]?.());
    }

    /** Puts it up, with the tabs it had, if the page has reloaded. */
    start() {
        const {win} = this;
        const root = document.documentElement.classList;
        root.add("app-window", platform.name);
        // Before the consoles', which take theirs as they're put up.
        addEventListener("keydown", (e) => this.key(e), true);
        const seen = () => root.toggle("unfocused", !document.hasFocus());
        addEventListener("focus", seen);
        addEventListener("blur", seen);
        const bars = platform.tabsOnTop ? [this.strip, this.nav] : [this.nav, this.strip];
        document.body.append(...bars, this.pages, this.toast, this.picker, this.menu, this.tabMenu);
        const {frame} = win;
        if (frame) {
            root.add("own");
            if (material()) root.add(material());
            frame.onState(() => {
                root.toggle("maximized", Boolean(frame.state.maximized));
                root.toggle("fullscreen", Boolean(frame.state.fullscreen));
                this.strip.requestUpdate();
                this.nav.requestUpdate();
            });
            const {resize} = frame;
            if (resize) document.body.append(...EDGES.map((edge) => windowEdge(edge, resize)));
        }
        const {places, front} = savedPlaces();
        for (const place of places) this.add(place);
        this.show(this.tabs[front] ?? this.tabs[0]);
    }

    /**
     * Adds a tab, behind the one in front.
     * @param {Place} place
     * @param {number} [at]
     */
    add(place, at = this.tabs.length) {
        const tab = new Tab(place, this);
        this.tabs.splice(at, 0, tab);
        this.pages.append(tab.el);
        tab.conn.connect();
        return tab;
    }

    /**
     * Opens a tab, in front.
     * @param {Place} place
     * @param {number} [at]
     */
    open(place, at) {
        this.show(this.add(place, at));
    }

    /**
     * Puts a tab in front.
     * @param {Tab} tab
     */
    show(tab) {
        if (tab === this.front) return;
        const last = this.front;
        this.front = tab;
        tab.setFront(true); // first, so the focus goes from one to the other
        last?.setFront(false);
        this.nav.close();
        this.nav.client = tab.client;
        this.nav.places = tab.places;
        this.changed();
    }

    /** Something shown may have changed, in a tab, or of them. */
    changed() {
        this.redraw ||= requestAnimationFrame(() => {
            this.redraw = 0;
            this.update();
        });
    }

    update() {
        const {tabs, front, strip, nav} = this;
        if (!front) return;
        strip.tabs = [...tabs];
        strip.front = front;
        strip.requestUpdate();
        nav.requestUpdate();
        if (front.title) this.setTitle(front.title);
        const ids = tabs.map((t) => t.session.id).filter(Boolean).join(",");
        if (ids !== this.ids) this.win.showing(ids.split(","));
        this.ids = ids;
        this.save();
    }

    /** @param {string} title */
    setTitle(title) {
        if (title === this.title) return;
        this.title = title;
        this.win.setTitle(title);
    }

    /** Keeps the tabs for if the page reloads. */
    save() {
        savePlaces(this.tabs.map((t) => t.place), this.tabs.indexOf(/** @type {Tab} */ (this.front)));
    }

    /** @param {string} id a session's */
    showing(id) {
        return this.tabs.find((t) => t.session.id === id);
    }

    /** Another tab, with a shell in the folder of one: the one in front. */
    newTab(tab = this.front) {
        if (tab) this.open(beside(tab.place, {dir: tab.session.dir}));
    }

    /** @param {Tab} tab */
    newWindow(tab) {
        this.win.open(beside(tab.place, {dir: tab.session.dir}));
    }

    /**
     * Closes a tab, as the user asked: its shell ends soon, unless it's
     * opened again.
     * @param {Tab} tab
     */
    close(tab) {
        if (this.tabs.length === 1) return this.win.close();
        const {session, place, folder} = tab;
        const at = this.tabs.indexOf(tab);
        const lost = Boolean(session.id) && !session.ended && !tab.client.unused;
        this.remove(tab);
        if (lost) this.toast.show(`Closed ${folder}`, {text: "Reopen", run: () => this.open(place, Math.min(at, this.tabs.length))});
    }

    /**
     * A tab's session has ended, or been left: the tab goes, and with the
     * last, the window.
     * @param {Tab} tab
     */
    ended(tab) {
        if (this.tabs.length === 1) return this.win.close();
        if (tab.session.detaching) this.toast.show(`Detached from ${tab.folder}: its session is still running`);
        this.remove(tab);
    }

    /** @param {Tab} tab not the only one */
    remove(tab) {
        const at = this.tabs.indexOf(tab);
        if (at < 0) return;
        this.tabs.splice(at, 1);
        if (tab === this.front) this.show(this.tabs[Math.min(at, this.tabs.length - 1)]);
        tab.dispose();
        this.changed();
    }

    /**
     * @param {Tab} tab
     * @param {number} to
     */
    move(tab, to) {
        this.tabs.splice(this.tabs.indexOf(tab), 1);
        this.tabs.splice(to, 0, tab);
        this.update(); // now: the strip has let go of it
    }

    /**
     * A tab, to another window, which attaches to its session.
     * @param {Tab} tab
     * @param {(place: Place) => void} to one of its own
     */
    moveOut(tab, to = this.win.open) {
        if (this.tabs.length === 1 || !tab.session.id) return;
        to(tab.place);
        this.remove(tab);
    }

    showPlaces() {
        const {picker, front} = this;
        if (picker.open) return picker.hidePopover();
        front?.places.list();
        front?.view.focusInput(); // where the focus goes back to
        picker.show();
    }

    /**
     * What the picker offers in a tab, and does.
     * @param {Tab} tab
     * @returns {ConstructorParameters<typeof import("./places.js").Places>[2]}
     */
    choices(tab) {
        return {
            first: () => [
                {text: "New tab", detail: keyFor("window", "newTab"), run: () => this.newTab(tab)},
                {text: "New window", detail: keyFor("everywhere", "newWindow"), run: () => this.newWindow(tab)},
                ...(tab.session.connected ? [{text: "Detach", detail: "Close the tab, and leave its session running", run: () => tab.session.detach()}] : []),
            ],
            open: (place) => this.instead(tab, place),
            attach: async (place) => {
                const id = place.session ?? "";
                const shown = this.showing(id);
                if (shown) return this.show(shown);
                if (!await raise(id)) this.instead(tab, place);
            },
            shows: (id) => Boolean(this.showing(id)),
            change: () => {
                this.changed();
                this.picker.requestUpdate();
            },
        };
    }

    /**
     * Opens a place in a tab: in place of the one it's asked in, if nothing
     * has been done there.
     * @param {Tab} tab
     * @param {Place} place
     */
    instead(tab, place) {
        const {unused} = tab.client;
        this.open(place, unused ? this.tabs.indexOf(tab) : undefined);
        if (unused) this.remove(tab);
    }

    /** What the window's menu does, or a Mac's menu bar (native_darwin.go). */
    commands = {
        newTab: () => this.newTab(),
        newWindow: () => this.front && this.newWindow(this.front),
        closeTab: () => this.front && this.close(this.front),
        places: () => this.showPlaces(),
        detach: () => this.front?.session.detach(),
        find: () => this.front?.view.finder.show(),
        variables: () => this.front?.toggleVariables(),
    };

    /** The window's menu. */
    items() {
        const {commands} = this;
        const tab = /** @type {Tab} */ (this.front);
        const {session} = tab;
        return [
            {text: "New tab", key: keyFor("window", "newTab"), run: commands.newTab},
            {text: "New window", key: keyFor("everywhere", "newWindow"), run: commands.newWindow},
            null,
            {text: "Go to session or host…", key: keyFor("everywhere", "places"), run: commands.places},
            {text: "Detach from session", disabled: !session.connected, run: commands.detach},
            null,
            {text: "Find…", key: keyFor("everywhere", "find"), run: commands.find},
            {text: tab.variables ? "Hide variables" : "Show variables", disabled: session.ended, run: commands.variables},
        ];
    }

    /**
     * A tab's own menu.
     * @param {Tab} tab
     */
    tabItems(tab) {
        const only = this.tabs.length === 1;
        return [
            {text: "New tab in this folder", run: () => this.newTab(tab)},
            {text: "Move to new window", disabled: only || !tab.session.id, run: () => this.moveOut(tab)},
            null,
            {text: "Close tab", key: keyFor("window", "closeTab"), run: () => this.close(tab)},
            {text: "Close other tabs", disabled: only, run: () => {
                this.show(tab);
                for (const other of [...this.tabs]) if (other !== tab) this.remove(other);
            }},
        ];
    }

    /**
     * The window's keys, wherever the focus is; but a program reading keys
     * gets those a terminal's would, save the one that goes to another tab.
     * @param {KeyboardEvent} e
     */
    key(e) {
        if (e.isComposing || isRawInput(e.target) && forProgram(e) && !matches(e, "Ctrl-Tab")) return;
        const {tabs} = this;
        const front = /** @type {Tab} */ (this.front);
        const step = (/** @type {number} */ by) => this.show(tabs[(tabs.indexOf(front) + by + tabs.length) % tabs.length]);
        dispatch(e, bindings("window", {
            // One, however long it's held.
            newTab: (e) => void (e.repeat || this.newTab()),
            closeTab: (e) => void (e.repeat || this.close(front)),
            nextTab: () => step(1),
            previousTab: () => step(-1),
            goToTab: (e) => {
                const tab = tabs[Number(e.key) - 1];
                if (tab) this.show(tab);
            },
            lastTab: () => this.show(tabs[tabs.length - 1]),
            address: () => this.nav.edit(),
        }));
    }
}

/**
 * A strip along an edge of the window, to size it by.
 * @param {string} edge
 * @param {(edge: string) => void} resize
 */
function windowEdge(edge, resize) {
    const el = document.createElement("div");
    el.className = `window-edge ${edge}`;
    el.addEventListener("mousedown", (e) => {
        e.preventDefault();
        if (e.button === 0) resize(edge);
    });
    return el;
}
