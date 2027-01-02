/**
 * The app's window: tabs of consoles, all on one host, under a strip of them
 * and a bar about the one in front. In a window of the app's own, whichever of
 * those the platform has on top is its title bar, which the page draws. A
 * browser's app window has one already.
 */
import {Actions, MENUS} from "./actions.js";
import {showHost, showShortcut} from "./boxes.js";
import {ALL, appURL, beside, sameHost} from "./app.js";
import {FileElement} from "../console/file-panel.js";
import {bindings, digit} from "../ui/keys.js";
import {launched, parsePlace} from "./launch.js";
import {MenuElement} from "../ui/menu.js";
import {NavbarElement, canStar} from "./navbar.js";
import {takeLook} from "./look.js";
import {fileAt} from "../console/opening.js";
import {APP_KEYS, keyFor} from "./app-keymap.js";
import {Page} from "./page.js";
import {PickerElement} from "../ui/picker.js";
import {conventions, tip} from "../ui/platform.js";
import {settings} from "./settings-file.js";
import {addShortcut, shortcutTo} from "./shortcuts.js";
import {TabbarElement} from "./tabbar.js";
import {TabStripElement} from "../ui/tab-strip.js";
import {TextSize} from "./text-size.js";
import {moveByTitleBar} from "./title-bar.js";
import {onTold} from "./window.js";

/** @typedef {import("./app-protocol").Place} Place */
/** @typedef {import("./tab.js").Tab} Tab */

/** Where the browser's own menu is of use, as it can paste: where one types, and a program's screen, as xterm.js has it do. */
const TYPED = "input, textarea, .cm-content, .xterm";

/** The edges a window with no frame of its own is sized by. */
const EDGES = ["n", "ne", "e", "se", "s", "sw", "w", "nw"];

export class AppWindow extends Page {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        super(win);
        /** The sessions the window was last told of. */
        this.ids = "";
        this.text = new TextSize({
            steady: (change, y) => this.front ? this.front.view.scroller.steady(change, y) : change(),
            magnify: (by, y) => this.front?.view.scroller.magnify(by, y),
            keep: (size) => win.keepTextSize(size),
        });

        this.sessions = new PickerElement("Sessions", () => this.places.sessionRows(), {box: false, none: "No other sessions"});
        this.sessions.id = "sessions";
        this.ports = new PickerElement("Forwarded ports", () => this.places.portChoices(), {box: false});
        this.ports.id = "ports";
        /** @type {TabStripElement<Tab>} */
        this.strip = new TabStripElement({
            show: (tab) => this.show(tab),
            close: (tab) => this.close(tab),
            move: (tab, to) => this.move(tab, to),
            picture: win.picture,
            drags: win.drags,
            carry: (tab, at) => win.carry(tab?.session.id && at ? {place: tab.place, label: tab.label, ...at} : null),
            moveOut: (tab, at) => {
                this.moveOut(tab, (place) => win.carry({place, label: tab.label, ...at, dropped: true}));
                this.update(this.front ?? tab);
            },
            over: (tab, e) => attached(tab) ? document.elementsFromPoint(e.clientX, e.clientY).find((el) => el.matches(".sessions")) : undefined,
            shown: () => undefined, // the button only has it go
            drop: (tab) => {
                this.actions.run("detach", tab);
                this.update(this.front ?? tab); // now: the strip has let go of it
            },
            off: () => {},
            only: () => this.tabs.length < 2,
            menu: (tab, e) => {
                this.menuTab = tab;
                this.tabMenu.showAt(e.clientX, e.clientY);
            },
        }, tip("Close tab", keyFor("closeTab")));
        /** For the buttons by the tabs, or in the bar. */
        const opens = {
            newTab: () => this.act("newTab"),
            newMenu: (/** @type {MouseEvent} */ e) => this.newMenu.showAt(e.clientX, e.clientY),
        };
        this.bar = new TabbarElement(this.strip, this.places, this.sessions, opens, win.frame);
        /** @type {Tab | undefined} whose menu it is */
        this.menuTab = undefined;
        this.tabMenu = new MenuElement(() => this.menuTab ? this.actions.menu(MENUS.tab, this.menuTab) : []);
        this.newMenu = new MenuElement(() => {
            if (!this.front) return [];
            const shells = this.shellItems(this.front);
            const {places} = this;
            const shortcuts = settings.shortcuts.filter((s) => places.here(s)).map((s) => ({text: s.name, asWritten: true, run: () => this.open(places.shortcutPlace(s))}));
            return [this.actions.menu(MENUS.new, this.front), shortcuts, shells].filter((items) => items.length).flatMap((items, i) => i ? [null, ...items] : items);
        });
        /** @type {(import("../ui/menu.js").MenuItem | null)[]} what can be done with what was right-clicked in a console or a panel */
        this.textItems = [];
        this.textMenu = new MenuElement(() => this.textItems);
        this.menu = new MenuElement(() => this.front ? this.actions.menu(MENUS.window, this.front) : []);
        this.nav = new NavbarElement(this.menu, this.places, this.sessions, this.ports, {
            ...opens,
            find: () => this.act("find"),
            goTo: (path) => this.front?.goTo(path),
            note: (text) => this.toast.show(text),
            star: () => this.act("star"),
            host: () => this.act("hostColor"),
        }, win.frame);
        onTold("show", (id) => {
            const tab = this.showing(id);
            if (tab) this.show(tab);
        });
        onTold("offer", (tab) => {
            const ours = tab && this.front && sameHost(parsePlace(tab.place), this.front.place); // another host's gets a window
            this.strip.offer(ours ? tab : null);
        });
        onTold("dragged", (at) => this.strip.dragged(at));
        onTold("take", (place) => this.open(parsePlace(place), this.strip.offered));
        onTold("action", (name) => this.act(name));
    }

    start() {
        const {popup, frame} = this.win;
        const root = document.documentElement.classList;
        takeLook(frame, () => {
            seen();
            this.bar.requestUpdate();
            this.nav.requestUpdate();
        });
        addEventListener("contextmenu", (e) => this.contextMenu(e));
        // The page is without the keyboard as a menu of the system's is
        // open, or the window's being moved, though the window is still the
        // one in use: which its own state says, where the app tells it.
        const seen = () => root.toggle("unfocused", !(frame?.state.active ?? document.hasFocus()));
        addEventListener("focus", seen);
        addEventListener("blur", seen);
        MenuElement.system = popup;
        // Going (closed, reloaded): tell the app, so it doesn't wait for this
        // window to come back. A beacon is what browsers reliably send as a
        // page goes.
        if (launched().app === "window") addEventListener("pagehide", () => navigator.sendBeacon(appURL("/bye")));
        this.text.start();
        document.body.append(this.bar, this.nav, this.sessions, this.ports, this.menu, this.tabMenu, this.newMenu, this.textMenu);
        if (frame) {
            moveByTitleBar(frame);
            const {resize} = frame;
            if (resize) document.body.append(...EDGES.map((edge) => windowEdge(edge, resize)));
        }
        super.start();
    }

    settle() {
        super.settle();
        this.text.setUsual(settings.fontSize);
    }

    /**
     * Saves a shortcut to a folder, and to run a command there, if one's
     * given; and shows it, or the one there is, to change.
     * @param {Tab} tab
     * @param {string} folder with home as ~
     * @param {string} [run]
     */
    async star(tab, folder, run) {
        const {places, nav} = this;
        const saved = shortcutTo(places.at, folder, run);
        try {
            const shortcut = saved ?? await addShortcut(places.at, folder, run);
            await showShortcut(nav.star, saved ? "Shortcut" : "Shortcut added", shortcut, places);
        } catch (e) {
            this.toast.show(e instanceof Error ? e.message : String(e));
        }
    }

    /**
     * The browser's own menu is only for where one types: the rest of it is
     * for web pages. A Mac's is for selected text too, as it has more for that.
     * Elsewhere there's the window's, or none.
     * @param {MouseEvent} e
     */
    contextMenu(e) {
        const target = /** @type {Element} */ (e.target);
        const text = target.closest("rag-console, rag-file, rag-variables") && selectedIn(target);
        if (e.defaultPrevented || target.closest(TYPED) || text && conventions.browserTextMenu) return;
        e.preventDefault();
        this.textItems = text ? [{text: "Copy", run: () => void this.win.copy(text)}] : this.consoleItems(target);
        if (this.textItems.length) this.textMenu.showAt(e.clientX, e.clientY);
    }

    /**
     * What can be done with a part of a console: a link, or a command.
     * @param {Element} el
     * @returns {(import("../ui/menu.js").MenuItem | null)[]}
     */
    consoleItems(el) {
        const tab = this.front;
        if (!tab || !el.closest("rag-console .cells")) return [];
        const link = el.closest("a.link");
        if (link instanceof HTMLAnchorElement) return link.protocol === "file:" ? this.fileItems(tab, link.href) : this.addressItems(tab, link.href);
        const command = el.closest(".command");
        const c = command instanceof HTMLElement && tab.session.find(Number(command.dataset.id));
        return [
            ...c ? [{text: "Copy command and output", run: () => void tab.view.copy(c)}] : [],
            ...c ? [{text: "Add shortcut…", run: () => void this.star(tab, tab.session.short(c.dir), c.input)}] : [],
            ...this.actions.menu([["find"]], tab),
        ];
    }

    /**
     * Opens a tab, in front; or on another host, a window.
     * @param {Place} place
     * @param {number} [at]
     */
    open(place, at) {
        if (this.front && !sameHost(place, this.front.place)) this.win.open(place);
        else this.show(this.add(place, at));
    }

    /**
     * Puts a tab in front.
     * @param {Tab} tab
     */
    show(tab) {
        super.show(tab);
        this.nav.close();
        this.nav.client = tab.client;
    }

    /** @param {Tab} front */
    update(front) {
        super.update(front);
        const {tabs, strip, bar, nav} = this;
        strip.tabs = tabs.filter((t) => t.session.leaving !== "detach"); // it goes once the host has said
        strip.front = front;
        strip.requestUpdate();
        bar.requestUpdate();
        nav.requestUpdate();
        this.sessions.requestUpdate();
        this.ports.requestUpdate();
        if (!this.places.ports.length) this.ports.hidePopover(); // with its button
        const ids = tabs.map((t) => t.session.id).filter(Boolean).join(",");
        if (ids !== this.ids) this.win.showing(ids.split(","));
        this.ids = ids;
    }

    /**
     * Closes a tab, as the user asked: its shell ends soon, unless it's
     * opened again.
     * @param {Tab} tab
     */
    close(tab) {
        if (this.tabs.length === 1) {
            tab.conn.bye(); // it's the tab they close, though the window goes too: see keepSessions
            return this.win.close();
        }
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
        const {state} = tab.session;
        if (state.is === "lost" && state.detached) this.toast.show(`Detached from ${tab.folder}: its session is still running`);
        this.remove(tab);
    }

    /**
     * Beside its console.
     * @param {Tab} tab
     * @param {string} uri
     * @param {Promise<import("../console/file-tab.js").File>} file
     */
    showFile(tab, uri, file) {
        tab.openPanel(new FileElement(uri, file), false);
    }

    /**
     * What can be done with a file a link in output names: what it opens in,
     * with what a click does first.
     * @param {Tab} tab
     * @param {string} uri
     * @returns {(import("../ui/menu.js").MenuItem | null)[]}
     */
    fileItems(tab, uri) {
        const {[tab.opener(uri)]: first, ...others} = {
            app: tab.session.desktop && {text: "Open", run: () => tab.openFile(uri, "app")},
            editor: Boolean(tab.editor) && {text: `Open in ${tab.editor}`, run: () => tab.openFile(uri, "editor")},
            panel: {text: "Open in side panel", run: () => tab.openFile(uri, "panel")},
        };
        return [
            ...[first, ...Object.values(others)].filter((item) => item !== false),
            null,
            {text: "Copy path", run: () => void this.win.copy(fileAt(uri).path)},
        ];
    }

    /**
     * And with a web page or an email address.
     * @param {Tab} tab
     * @param {string} url
     * @returns {(import("../ui/menu.js").MenuItem | null)[]}
     */
    addressItems(tab, url) {
        return [
            {text: "Open", run: () => void tab.openURL(url)},
            null,
            {text: "Copy link", run: () => void this.win.copy(url)},
        ];
    }

    /**
     * @param {Tab} tab
     * @param {number} to
     */
    move(tab, to) {
        this.tabs.splice(this.tabs.indexOf(tab), 1);
        this.tabs.splice(to, 0, tab);
        this.update(this.front ?? tab); // now: the strip has let go of it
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

    /**
     * What can be done to a tab: the one in front, or whose menu it is.
     * @type {Actions<Tab>}
     */
    actions = new Actions({
        ...this.doings,
        newTab: {run: (tab) => this.open(beside(tab.place, {dir: tab.session.dir}))},
        // Where windows open; in the same folder, if that's where it is.
        newWindow: {
            run: (tab) => {
                const usual = this.places.usual();
                this.win.open(sameHost(tab.place, usual) ? beside(tab.place, {dir: tab.session.dir}) : usual);
            },
        },
        // Those with no session to leave, or that have lost theirs, only close.
        detachWindow: {
            run: () => {
                for (const tab of [...this.tabs]) {
                    if (attached(tab)) tab.session.detach();
                    else this.remove(tab);
                }
            },
            can: () => this.tabs.some(attached),
        },
        attachAll: {run: (tab) => this.open(beside(tab.place, {session: ALL})), can: () => this.places.detached.length > 0},
        previousDir: {run: ({session}) => session.move(true), can: ({session}) => session.back && !session.running},
        nextDir: {run: ({session}) => session.move(false), can: ({session}) => session.forward && !session.running},
        address: {run: () => this.nav.editNext()},
        star: {
            run: (tab) => void this.star(tab, tab.session.short(tab.session.dir)),
            can: ({session}) => canStar(session),
            title: ({session}) => shortcutTo(this.places.at, session.short(session.dir)) && "Edit shortcut…",
        },
        hostColor: {run: () => void showHost(this.nav.host, this.places.host || "This computer", this.places.at)},
        largerText: {run: () => this.text.by(1)},
        smallerText: {run: () => this.text.by(-1)},
        usualText: {run: () => this.text.reset(), can: () => this.text.changed},
        nextTab: {run: (tab) => this.step(tab, 1), can: () => this.tabs.length > 1},
        previousTab: {run: (tab) => this.step(tab, -1), can: () => this.tabs.length > 1},
        moveOut: {run: (tab) => this.moveOut(tab), can: (tab) => this.tabs.length > 1 && Boolean(tab.session.id)},
        closeTab: {run: (tab) => this.close(tab)},
        closeOthers: {
            run: (tab) => {
                this.show(tab);
                for (const other of [...this.tabs]) if (other !== tab) this.remove(other);
            },
            can: () => this.tabs.length > 1,
        },
    });

    /**
     * Shows the tab so many after one, around the ends.
     * @param {Tab} tab
     * @param {number} by
     */
    step(tab, by) {
        const {tabs} = this;
        this.show(tabs[(tabs.indexOf(tab) + by + tabs.length) % tabs.length]);
    }

    /** The window's own too. */
    keys() {
        const {tabs} = this;
        return [...super.keys(), ...bindings(APP_KEYS.window, {
            // One, however long it's held.
            newTab: (e) => void (e.repeat || this.act("newTab")),
            closeTab: (e) => void (e.repeat || this.act("closeTab")),
            nextTab: () => this.act("nextTab"),
            previousTab: () => this.act("previousTab"),
            goToTab: (e) => {
                const tab = tabs[Number(digit(e)) - 1];
                if (tab) this.show(tab);
            },
            lastTab: () => this.show(tabs[tabs.length - 1]),
            address: () => this.act("address"),
            largerText: () => this.act("largerText"),
            smallerText: () => this.act("smallerText"),
            usualText: () => this.act("usualText"),
        })];
    }
}

/** Whether a tab has a session it can leave. @param {Tab} tab */
function attached({session}) {
    return session.ready && Boolean(session.id);
}

/** The text selected, if any of it's in an element. @param {Element} el */
function selectedIn(el) {
    const selection = getSelection();
    return selection && !selection.isCollapsed && selection.containsNode(el, true) ? selection.toString() : "";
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
