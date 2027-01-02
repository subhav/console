/**
 * A page of tabs, each a console or a conversation with an agent: what a browser's tab (browser-tab.js) and
 * the app's window (app-window.js) have in common. It shows one of them, the
 * one in front, with a palette, and notes over it.
 */
import {showAbout} from "./about.js";
import {Actions} from "./actions.js";
import {ALL, NEW, beside, raise} from "./app.js";
import {letLoose} from "./balloon.js";
import {closeCheatSheet, showCheatSheet} from "./cheat-sheet.js";
import {forProgram, isRawInput} from "../console/console.js";
import {APP_KEYS} from "./app-keymap.js";
import {bindings, dispatch, matches} from "../ui/keys.js";
import {savePlaces, savedPlaces} from "./launch.js";
import {PickerElement} from "../ui/picker.js";
import {Places} from "./places.js";
import {showPhones} from "./phones.js";
import {menuText} from "../ui/platform.js";
import {onSettings, trouble, trying} from "./settings-file.js";
import {AgentTab} from "./agent-tab.js";
import {ConsoleTab} from "./console-tab.js";
import {ToastElement} from "../ui/toast.js";

/** @typedef {import("./pane.js").Pane} Pane */
/** @typedef {import("./app-protocol").Place} Place */
/** @typedef {ConsoleTab | AgentTab | import("./view-tab.js").ViewTab} Tab */

/**
 * An action that's only for a console, as what's in the tab.
 * @param {import("./actions.js").Doing<ConsoleTab>} doing
 * @returns {import("./actions.js").Doing<Tab>}
 */
export const onConsole = ({run, can, title}) => ({
    run: (tab) => tab instanceof ConsoleTab && run(tab),
    can: (tab) => tab instanceof ConsoleTab && (can?.(tab) ?? true),
    title: (tab) => tab instanceof ConsoleTab ? title?.(tab) : undefined,
});

/** Keys with plain Ctrl that a terminal's window keeps from its programs. */
const TERMINALS = ["Ctrl-Tab", "Ctrl-,", "Ctrl-=", "Ctrl-+", "Ctrl--", "Ctrl-0"];

/**
 * Says "update" as it shows what's changed: in a tab, or in which there are, and where.
 * @abstract
 * @template {Pane} [P=Pane]
 */
export class Page extends EventTarget {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        super();
        this.win = win;
        /** @type {P[]} one, from its start; or if it's split, two, from left to right */
        this.panes = [];
        /** @type {P | undefined} the one with the focus */
        this.pane = undefined;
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
        this.pane = this.addPane();
        const {places, panes, fronts} = savedPlaces();
        places.forEach((place, i) => this.add(place, undefined, this.panes[panes[i] ?? 0] ?? this.addPane()));
        for (const i of fronts) this.show(this.tabs[i] ?? this.tabs[0]);
        this.settle();
        // A middle click on a tab or a link is for that alone. On Linux, it
        // would then paste the selection too, wherever the focus is by now.
        addEventListener("mouseup", (e) => {
            if (e.button === 1 && /** @type {Element} */ (e.target).closest("[role=tab], a")) e.preventDefault();
        });
        // Sessions may have been left, or have ended, while the user was elsewhere.
        addEventListener("focus", () => this.front?.dir && this.places.refresh());
    }

    /** All of them, those of the first pane first. @returns {Tab[]} */
    get tabs() {
        return this.panes.flatMap(({tabs}) => tabs);
    }

    /** The tab with the focus. @returns {Tab | undefined} */
    get front() {
        return this.pane?.front;
    }

    /** The tabs that are shown: that, and if the page is split, the other pane's. @returns {Tab[]} */
    get fronts() {
        return this.panes.flatMap(({front}) => front ?? []);
    }

    get split() {
        return this.panes.length > 1;
    }

    /** @param {import("./tab.js").Tab} tab @returns {P | undefined} the pane it's in, unless it's gone */
    paneOf(tab) {
        return this.panes.find(({tabs}) => tabs.some((t) => Object.is(t, tab)));
    }

    /** @abstract @returns {P} one with nothing in it yet */
    newPane() {
        throw new Error("abstract");
    }

    /** Has one more, for a tab to be put in. @param {boolean} [first] on the left */
    addPane(first = false) {
        const pane = this.newPane();
        this.panes.splice(first ? 0 : this.panes.length, 0, pane);
        return pane;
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
        for (const tab of this.tabs) tab.settle();
        if (this.front?.dir) this.places.refresh(); // the usual shell may be another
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

    /** Whether what's beside a tab's is a tab too, in the other pane, and not in a panel. @returns {boolean} */
    get divides() {
        return false;
    }

    /**
     * Shows something of a tab's in the other pane.
     * @abstract
     * @param {import("./tab.js").Tab} tab
     * @param {import("./panel.js").Content} content
     * @param {boolean} focus
     */
    beside(tab, content, focus) {}

    /**
     * Shows a file a link names, which the server can't open.
     * @abstract
     * @param {import("./tab.js").Tab} tab
     * @param {string} uri
     * @param {Promise<import("../console/file-tab.js").File>} file
     */
    showFile(tab, uri, file) {}

    /** Those there'd be without one: with it goes what only shows something of it. @param {Tab} tab */
    without(tab) {
        return this.tabs.filter((t) => t !== tab && t.from !== tab);
    }

    /**
     * Adds a tab, behind the one in front.
     * @param {Place} place
     * @param {number} [at] among those of its pane: if not said, after them
     * @param {P} [pane] if not the one with the focus
     * @returns {Tab}
     */
    add(place, at, pane = this.pane) {
        const tab = place.agent ? new AgentTab(place, this) : new ConsoleTab(place, this);
        pane?.insert(tab, at);
        this.pages.append(tab.el);
        if (place.session === ALL) this.attachAll(tab);
        else tab.connect();
        return tab;
    }

    /**
     * Has a tab for each session that's detached, the oldest first, in place of one
     * that's yet to connect; or if there's none, that starts one.
     * @param {Tab} tab
     */
    async attachAll(tab) {
        await this.places.listSessions();
        const pane = this.paneOf(tab);
        if (!pane) return; // closed since
        const all = this.places.detached.sort((a, b) => (a.started ?? 0) - (b.started ?? 0));
        if (!all.length) {
            tab.place = {...tab.place, session: undefined};
            return tab.connect();
        }
        const at = pane.tabs.indexOf(tab) + 1;
        const [first] = all.map((s, i) => this.add(this.places.sessionPlace(s), at + i, pane));
        if (tab === this.front) this.show(first);
        this.remove(tab);
    }

    /**
     * Puts a tab in front.
     * @param {Tab} tab
     * @param {boolean} [focus] whether it takes the focus: not if the user has put that somewhere in it
     */
    show(tab, focus = true) {
        const pane = this.paneOf(tab);
        if (!pane || tab === this.front) return;
        const last = pane.front;
        pane.front = tab;
        this.pane = pane;
        for (const t of this.fronts) t.el.classList.toggle("aside", t !== tab);
        tab.setFront(true, focus); // first, so the focus goes from one to the other
        if (last !== tab) last?.setFront(false);
        this.changed();
    }

    /** @param {Tab} tab not the only one */
    remove(tab) {
        if (!this.tabs.includes(tab)) return;
        for (const view of this.tabs.filter((t) => t.from === tab)) this.remove(view);
        const back = tab === this.front && this.tabs.find((t) => t === tab.from);
        this.takeOut(tab);
        if (back) this.show(back); // from what's shown beside it, to it
        tab.dispose();
        this.changed();
    }

    /**
     * Takes a tab out of its pane. If it was shown, the one by it is; and if it
     * was the last there, that goes too, but for the only one.
     * @param {Tab} tab
     */
    takeOut(tab) {
        const pane = this.paneOf(tab);
        const next = pane?.take(tab);
        if (!pane || tab !== pane.front) return;
        pane.front = undefined;
        tab.setFront(false);
        if (!next && this.split) this.panes.splice(this.panes.indexOf(pane), 1);
        if (pane === this.pane) {
            const shown = next ?? this.fronts[0];
            if (shown) this.show(shown);
        } else if (next) {
            pane.front = next;
            next.el.classList.add("aside");
            next.setFront(true, false);
        }
    }

    /**
     * Goes back to a tab's own session, which it has left: the one time a
     * tab is used again.
     * @param {Tab} tab
     * @param {string} session
     */
    reattach(tab, session) {
        const pane = this.paneOf(tab);
        this.show(this.add(beside(tab.place, {session, agent: tab.place.agent}), pane?.tabs.indexOf(tab), pane));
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
        const active = front.from ?? front;
        const kept = this.panes.map(({tabs, front}) => ({tabs: tabs.filter((t) => !t.from), front})).filter(({tabs}) => tabs.length);
        const tabs = kept.flatMap(({tabs}) => tabs);
        const fronts = kept.map(({tabs, front}) => tabs.find((t) => t === active) ?? tabs.find((t) => t === front) ?? tabs[0]);
        savePlaces(tabs.map((t) => t.place), {
            panes: kept.flatMap(({tabs}, i) => tabs.map(() => i)),
            fronts: [...fronts.filter((t) => t !== active), ...fronts.filter((t) => t === active)].map((t) => tabs.indexOf(t)),
        });
        this.dispatchEvent(new Event("update"));
    }

    /** @param {string} id a session's */
    showing(id) {
        return this.tabs.find((t) => t.id === id);
    }

    /** Whether it's a tab's that has left it, and only waits for the host to say so. @param {string} id */
    leaves(id) {
        return Boolean(this.showing(id)?.leaving);
    }

    showPalette() {
        const {palette, front} = this;
        if (palette.open) return palette.hidePopover();
        this.places.listSessions();
        this.places.listHosts();
        front?.focus(); // where the focus goes back to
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
            run: () => this.open(beside(tab.place, {dir: tab.dir, shell})),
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
            shows: (id) => Boolean(this.showing(id)) && !this.leaves(id),
            leaves: (id) => this.leaves(id),
            change: () => {
                this.changed();
                this.palette.requestUpdate();
            },
        };
    }

    /** What each action on a tab does, in any kind of page. */
    doings = /** @satisfies {ConstructorParameters<typeof Actions<Tab>>[0]} */ ({
        // With a shell in the same folder.
        newWindow: {run: (tab) => this.win.open(beside(tab.place, {dir: tab.dir}))},
        newAgentTab: {run: (tab) => tab.newConversation(), offered: () => trying("agents")},
        detach: {run: (tab) => tab.detach(), can: (tab) => tab.attached},
        find: {run: (tab) => tab.find(), can: (tab) => tab.finds},
        stop: {run: (tab) => tab.stop(), can: (tab) => tab.running},
        variables: onConsole({
            run: (tab) => tab.toggleVariables(),
            can: (tab) => !tab.session.ended,
            title: (tab) => tab.variables || tab.variablesTab ? "Hide variables" : "Show variables",
        }),
        refer: {
            ...onConsole({run: (tab) => tab.view.copyReference(), can: (tab) => tab.session.ready && Boolean(tab.session.log)}),
            offered: () => trying("agents"),
        },
        palette: {run: () => this.showPalette()},
        phones: {run: () => showPhones(() => this.win.openSettings()), offered: () => trying("phones")},
        settings: {run: () => this.win.openSettings()},
        keys: {run: () => showCheatSheet(this.win.app)},
        about: {run: (tab) => showAbout(() => tab instanceof ConsoleTab && letLoose(tab))},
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
