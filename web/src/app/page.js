/**
 * A page of consoles, each a Tab: what a browser's tab (browser-tab.js) and
 * the app's window (app-window.js) have in common. It shows one of them, the
 * one in front, with a palette, and notes over it.
 */
import {showAbout} from "./about.js";
import {Actions} from "./actions.js";
import {ALL, beside, raise} from "./app.js";
import {letLoose} from "./balloon.js";
import {closeCheatSheet, showCheatSheet} from "./cheat-sheet.js";
import {forProgram, isRawInput} from "../console/console.js";
import {APP_KEYS} from "./app-keymap.js";
import {bindings, dispatch, matches} from "../ui/keys.js";
import {savePlaces, savedPlaces} from "./launch.js";
import {PickerElement} from "../ui/picker.js";
import {Places} from "./places.js";
import {menuText} from "../ui/platform.js";
import {onSettings, statusIn, trouble} from "./settings-file.js";
import {Tab} from "./tab.js";
import {ToastElement} from "../ui/toast.js";

/** @typedef {import("./app-protocol").Place} Place */

/** Keys with plain Ctrl that a terminal's window keeps from its programs. */
const TERMINALS = ["Ctrl-Tab", "Ctrl-,", "Ctrl-=", "Ctrl-+", "Ctrl--", "Ctrl-0"];

/** @abstract */
export class Page {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        this.win = win;
        /** @type {Tab[]} */
        this.tabs = [];
        /** @type {Tab | undefined} */
        this.front = undefined;
        this.places = new Places(() => this.front ?? this.tabs[0], this.going());
        this.redraw = 0;
        /** The title the window was last told of. */
        this.title = "";
        this.pages = document.createElement("main");
        this.toast = new ToastElement();
        this.palette = new PickerElement("Action, session or host", (typed) => this.front ? this.offered(this.front, typed) : []);
    }

    /** Puts up the tabs it had, if the page has reloaded; or the first. */
    start() {
        // Before the consoles', which take theirs as they're put up.
        addEventListener("keydown", (e) => this.key(e), true);
        document.body.append(this.pages, this.toast, this.palette);
        onSettings(() => this.settle());
        const {places, front} = savedPlaces();
        for (const place of places) this.add(place);
        this.show(this.tabs[front] ?? this.tabs[0]);
        this.settle();
        // A middle click on a tab or a link is for that alone. On Linux, it
        // would then paste the selection too, wherever the focus is by now.
        addEventListener("mouseup", (e) => {
            if (e.button === 1 && /** @type {Element} */ (e.target).closest("[role=tab], a")) e.preventDefault();
        });
        // Sessions may have been left, or have ended, while the user was elsewhere.
        addEventListener("focus", () => this.front?.session.ready && this.places.refresh());
    }

    /**
     * The page's keys, wherever the focus is; but a program reading keys
     * gets those a terminal's would: so not the one that goes to another tab,
     * or those that size the text.
     * @param {KeyboardEvent} e
     */
    key(e) {
        if (e.isComposing || isRawInput(e.target) && forProgram(e) && !TERMINALS.some((k) => matches(e, k))) return;
        dispatch(e, this.keys());
    }

    /** @returns {import("../ui/keys.js").Binding[]} */
    keys() {
        return bindings(APP_KEYS.page, {
            settings: () => this.act("settings"),
            keys: (e) => void (e.repeat || closeCheatSheet() || this.act("keys")),
        });
    }

    /** Has the page be as the settings say, but for what style sheets do. */
    settle() {
        for (const {view} of this.tabs) {
            view.promptShows = statusIn("prompt");
            view.requestUpdate();
        }
        if (this.front?.session.ready) this.places.refresh(); // the usual shell may be another
        this.changed();
        if (trouble) this.toast.show(trouble);
    }

    /**
     * Opens a console somewhere else, beside this one.
     * @abstract
     * @param {Place} place
     */
    open(place) {}

    /**
     * A tab's shell has exited, or its session been left.
     * @abstract
     * @param {Tab} tab
     */
    ended(tab) {}

    /**
     * Shows a file a link names, which the server can't open.
     * @abstract
     * @param {Tab} tab
     * @param {string} uri
     * @param {Promise<import("../console/file-tab.js").File>} file
     */
    showFile(tab, uri, file) {}

    /**
     * Adds a tab, behind the one in front.
     * @param {Place} place
     * @param {number} [at]
     */
    add(place, at = this.tabs.length) {
        const tab = new Tab(place, this);
        tab.view.promptShows = statusIn("prompt");
        this.tabs.splice(at, 0, tab);
        this.pages.append(tab.el);
        if (place.session === ALL) this.attachAll(tab);
        else tab.conn.connect();
        return tab;
    }

    /**
     * Attaches a tab that's yet to connect to the oldest session that's
     * detached, and others after it to the rest; or if there's none, it
     * starts one.
     * @param {Tab} tab
     */
    async attachAll(tab) {
        await this.places.listSessions();
        const at = this.tabs.indexOf(tab);
        if (at < 0) return; // closed since
        const ids = this.places.detached.sort((a, b) => (a.started ?? 0) - (b.started ?? 0)).map((s) => s.id);
        tab.place = {...tab.place, session: ids.shift()};
        tab.conn.connect();
        ids.forEach((session, i) => this.add(beside(tab.place, {session}), at + 1 + i));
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
        this.changed();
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
     * Goes back to a tab's own session, which it has left: the one time a
     * tab is used again.
     * @param {Tab} tab
     * @param {string} session
     */
    reattach(tab, session) {
        this.show(this.add(beside(tab.place, {session}), this.tabs.indexOf(tab)));
        this.remove(tab);
    }

    /** Updates the page, on the next frame: something shown may have changed, in a tab or in which tabs there are. */
    changed() {
        this.redraw ||= requestAnimationFrame(() => {
            this.redraw = 0;
            if (this.front) this.update(this.front);
        });
    }

    /** Shows what's changed. @param {Tab} front */
    update(front) {
        if (front.title && front.title !== this.title) {
            this.title = front.title;
            this.win.setTitle(front.title);
        }
        // For if the page reloads.
        savePlaces(this.tabs.map((t) => t.place), this.tabs.indexOf(front));
    }

    /** @param {string} id a session's */
    showing(id) {
        return this.tabs.find((t) => t.session.id === id);
    }

    showPalette() {
        const {palette, front} = this;
        if (palette.open) return palette.hidePopover();
        this.places.listSessions();
        this.places.listHosts();
        front?.view.focusInput(); // where the focus goes back to
        palette.showPopover();
    }

    /**
     * What the palette offers.
     * @param {Tab} tab the one in front
     * @param {string} typed
     * @returns {import("../ui/choices.js").Choice[]}
     */
    offered(tab, typed) {
        return [...this.actions.choices(tab), ...this.shellItems(tab).map((i) => ({...i, text: menuText(i.text)})), ...this.places.shortcutChoices(), ...this.places.sessionChoices(), ...this.places.hostChoices(typed)];
    }

    /**
     * To open a tab with another shell the host has, in the same folder.
     * @param {Tab} tab
     * @returns {import("../ui/menu.js").MenuItem[]}
     */
    shellItems(tab) {
        return this.places.shells.map((shell) => ({
            text: `New tab with ${shell.split("/").at(-1)}`,
            run: () => this.open(beside(tab.place, {dir: tab.session.dir, shell})),
        }));
    }

    /**
     * How it goes to other places: always in another tab, or a window.
     * @returns {ConstructorParameters<typeof Places>[1]}
     */
    going() {
        return {
            open: (place) => this.win.open(place),
            opens: this.win.app ? "new window" : "",
            tab: (place) => this.open(place),
            attach: async (place) => {
                const id = place.session ?? "";
                const shown = this.showing(id);
                if (shown && !shown.left) return this.show(shown);
                if (!await raise(id)) this.open(place);
            },
            shows: (id) => Boolean(this.showing(id)),
            change: () => {
                this.changed();
                this.palette.requestUpdate();
            },
        };
    }

    /** What each action on a tab does, in any kind of page. */
    doings = /** @satisfies {ConstructorParameters<typeof Actions<Tab>>[0]} */ ({
        // With a shell in the same folder.
        newWindow: {run: (tab) => this.win.open(beside(tab.place, {dir: tab.session.dir}))},
        detach: {run: (tab) => tab.session.detach(), can: (tab) => tab.session.ready},
        find: {run: (tab) => tab.view.finder.show()},
        stop: {run: (tab) => tab.session.stop(), can: (tab) => Boolean(tab.session.running)},
        variables: {
            run: (tab) => tab.toggleVariables(),
            can: (tab) => !tab.session.ended,
            title: (tab) => tab.variables ? "Hide variables" : "Show variables",
        },
        palette: {run: () => this.showPalette()},
        settings: {run: () => this.win.openSettings()},
        keys: {run: () => showCheatSheet(this.win.app)},
        about: {run: (tab) => showAbout(() => letLoose(tab))},
    });

    /**
     * What can be done to a tab: the one in front, or whose menu it is.
     * @type {Actions<Tab>}
     */
    actions = new Actions(this.doings);

    /**
     * Does an action, to the tab in front: unless there's a dialog over it.
     * @param {import("./actions.js").ActionName} name
     */
    act(name) {
        if (this.front && !document.querySelector("dialog[open]")) this.actions.run(name, this.front);
    }
}
