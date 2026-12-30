/**
 * A page of tabs, each a console or a conversation with an agent: what a browser's tab (browser-tab.js) and
 * the app's window (app-window.js) have in common. It shows one of them, the
 * one in front, with a palette, and notes over it.
 */
import {showAbout} from "./about.js";
import {Actions} from "./actions.js";
import {ALL, NEW, beside, raise, savePlaces, savedPlaces} from "./app.js";
import {letLoose} from "./balloon.js";
import {forProgram, isRawInput} from "./console.js";
import {bindings} from "./keymap.js";
import {dispatch, matches} from "./keys.js";
import {PickerElement} from "./picker.js";
import {Places} from "./places.js";
import {showPhones} from "./phones.js";
import {menuText} from "./platform.js";
import {onSettings, trouble, trying} from "./settings-file.js";
import {AgentTab} from "./agent-tab.js";
import {ConsoleTab} from "./console-tab.js";
import {ToastElement} from "./toast.js";

/** @typedef {import("./app.js").Place} Place */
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
const TERMINALS = ["Ctrl-Tab", "Ctrl-=", "Ctrl-+", "Ctrl--", "Ctrl-0"];

/** @abstract */
/** Says "update" as it shows what's changed: in a tab, or in which there are, and where. */
export class Page extends EventTarget {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        super();
        this.win = win;
        /** @type {Tab[]} */
        this.tabs = [];
        /** @type {Tab | undefined} */
        this.front = undefined;
        /** @type {(Tab | undefined)[]} those shown: one, or, if the window is split, one in each half. One's in front, and has the focus */
        this.fronts = [];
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
        const {places, halves, fronts} = savedPlaces();
        places.forEach((place, i) => this.add(place, undefined, halves[i]));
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

    /** @returns {import("./keys.js").Binding[]} */
    keys() {
        return bindings("page", {settings: () => this.act("settings")});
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

    /** Whether what's beside a tab's is a tab too, in the other half of the window, and not in a panel. @returns {boolean} */
    get divides() {
        return false;
    }

    /**
     * Shows something of a tab's in the other half.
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
     * @param {Promise<import("./file-tab.js").File>} file
     */
    showFile(tab, uri, file) {}

    /**
     * The tabs in a half of the window. They're together in tabs, the first half's first.
     * @param {number} half
     */
    of(half) {
        return this.tabs.filter((t) => t.half === half);
    }

    /** Those there'd be without one: with it goes what only shows something of it. @param {Tab} tab */
    without(tab) {
        return this.tabs.filter((t) => t !== tab && t.from !== tab);
    }

    /** Whether the window has two halves, with tabs of their own. */
    get split() {
        return this.tabs.some((t) => t.half === 1);
    }

    /**
     * Adds a tab, behind the one in front.
     * @param {Place} place
     * @param {number} [at] among those of its half: if not said, after them
     * @param {number} [half]
     * @returns {Tab}
     */
    add(place, at, half = this.front?.half ?? 0) {
        const tab = place.agent ? new AgentTab(place, this) : new ConsoleTab(place, this);
        this.insert(tab, half, at);
        this.pages.append(tab.el);
        if (place.session === ALL) this.attachAll(tab);
        else tab.connect();
        return tab;
    }

    /** @param {Tab} tab @param {number} half @param {number} [at] */
    insert(tab, half, at = Infinity) {
        tab.half = half;
        this.tabs.splice((half ? this.of(0).length : 0) + Math.min(at, this.of(half).length), 0, tab);
    }

    /**
     * Has a tab for each session that's detached, the oldest first, in place of one
     * that's yet to connect; or if there's none, that starts one.
     * @param {Tab} tab
     */
    async attachAll(tab) {
        await this.places.listSessions();
        const at = this.of(tab.half).indexOf(tab);
        if (at < 0) return; // closed since
        const all = this.places.detached.sort((a, b) => (a.started ?? 0) - (b.started ?? 0));
        if (!all.length) {
            tab.place = {...tab.place, session: undefined};
            return tab.connect();
        }
        const [first] = all.map((s, i) => this.add(this.places.placeOf(s), at + 1 + i, tab.half));
        if (tab === this.front) this.show(first);
        this.remove(tab);
    }

    /**
     * Puts a tab in front.
     * @param {Tab} tab
     * @param {boolean} [focus] whether it takes the focus: not if the user has put that somewhere in it
     */
    show(tab, focus = true) {
        if (tab === this.front) return;
        const last = this.fronts[tab.half];
        this.front = this.fronts[tab.half] = tab;
        for (const t of this.fronts) t?.el.classList.toggle("aside", t !== tab);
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
     * Takes a tab out of those there are. If it was shown, one by it is; and
     * without the last of a half, the window is one again.
     * @param {Tab} tab
     */
    takeOut(tab) {
        const {half} = tab;
        const at = this.of(half).indexOf(tab);
        this.tabs.splice(this.tabs.indexOf(tab), 1);
        if (tab !== this.fronts[half]) return;
        const rest = this.of(half);
        const next = rest[Math.min(at, rest.length - 1)] ?? this.fronts[1 - half];
        this.fronts[half] = undefined;
        tab.setFront(false);
        if (!rest.length) this.join();
        if (!next) return;
        if (tab === this.front || !rest.length) {
            this.front = undefined;
            this.show(next);
        } else {
            this.fronts[half] = next;
            next.el.classList.add("aside");
            next.setFront(true, false);
        }
    }

    /** Has all tabs in one half, which is then the whole window. */
    join() {
        const [other] = this.fronts.filter((t) => t && t !== this.front);
        for (const t of this.tabs) t.half = 0;
        this.fronts = [this.front && this.tabs.includes(this.front) ? this.front : other];
        for (const t of this.tabs) if (t !== this.fronts[0]) t.setFront(false);
    }

    /**
     * Goes back to a tab's own session, which it has left: the one time a
     * tab is used again.
     * @param {Tab} tab
     * @param {string} session
     */
    reattach(tab, session) {
        this.show(this.add(beside(tab.place, {session, agent: tab.place.agent}), this.of(tab.half).indexOf(tab), tab.half));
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
        const kept = this.tabs.filter((t) => !t.from);
        const split = kept.some((t) => t.half !== kept[0].half);
        savePlaces(kept.map((t) => t.place), {
            halves: kept.map((t) => split ? t.half : 0),
            fronts: [...this.fronts.filter((t) => t !== front), front].flatMap((t) => t ? [kept.indexOf(/** @type {Tab} */ (t.from ?? t))] : []),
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
     * @returns {import("./choices.js").Choice[]}
     */
    offered(tab, typed) {
        return [...this.actions.choices(tab), ...this.shellItems(tab).map((i) => ({...i, text: menuText(i.text)})), ...this.places.sessionChoices(), ...this.places.hostChoices(typed)];
    }

    /**
     * To open a tab with another shell the host has, in the same folder.
     * @param {Tab} tab
     * @returns {import("./menu.js").MenuItem[]}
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
        newAgentTab: {run: (tab) => this.open(beside(tab.place, {dir: tab.dir, agent: NEW})), offered: () => trying("agents")},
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
        phones: {run: () => showPhones(() => this.win.openSettings()), offered: () => trying("phone")},
        settings: {run: () => this.win.openSettings()},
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
