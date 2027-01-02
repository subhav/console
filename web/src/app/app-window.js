/**
 * The app's window: tabs of consoles, all on one host, under a strip of them
 * and a bar about the one in front. In a window of the app's own, whichever of
 * those the platform has on top is its title bar, which the page draws. A
 * browser's app window has one already.
 */
import {Actions, MENUS} from "./actions.js";
import {showHost, showShortcut} from "./boxes.js";
import {ALL, appURL, beside, sameHost} from "./app.js";
import {APP_KEYS, keyFor} from "./app-keymap.js";
import {ConsoleTab} from "./console-tab.js";
import {drag, lookOf} from "../ui/drag.js";
import {Drops} from "./drops.js";
import {FileElement} from "../console/file-panel.js";
import {bindings, digit} from "../ui/keys.js";
import {launched, parsePlace} from "./launch.js";
import {MenuElement} from "../ui/menu.js";
import {NavbarElement, canStar} from "./navbar.js";
import {takeLook} from "./look.js";
import {fileAt} from "../console/opening.js";
import {OutputElement} from "../console/output-view.js";
import {Page, onConsole} from "./page.js";
import {Pane} from "./pane.js";
import {PickerElement} from "../ui/picker.js";
import {conventions, tip} from "../ui/platform.js";
import {settings, trying} from "./settings-file.js";
import {addShortcut, shortcutTo} from "./shortcuts.js";
import {SessionsElement} from "./sidebar.js";
import {TabbarElement} from "./tabbar.js";
import {TabStripElement} from "../ui/tab-strip.js";
import {TextSize} from "./text-size.js";
import {moveByTitleBar} from "./title-bar.js";
import {ViewTab} from "./view-tab.js";
import {onTold} from "./window.js";

/** @typedef {import("./app-protocol").Place} Place */
/** @typedef {import("./page.js").Tab} Tab */

/** Where the browser's own menu is of use, as it can paste: where one types, and a program's screen, as xterm.js has it do. */
const TYPED = "input, textarea, .cm-content, .xterm";

/** Where how the window is split is kept; and the least of it that a pane has, in px. */
const AT = "split-at", LEAST = 200;

/** The edges a window with no frame of its own is sized by. */
const EDGES = ["n", "ne", "e", "se", "s", "sw", "w", "nw"];

/** One with a strip its tabs are in, and the bar that's in, with buttons that open more there. */
class WindowPane extends Pane {
    /** @param {TabStripElement<Tab>} strip @param {TabbarElement} bar */
    constructor(strip, bar) {
        super();
        this.strip = strip;
        this.bar = bar;
    }
}

/** @extends {Page<WindowPane>} */
export class AppWindow extends Page {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        super(win);
        /** The sessions the window was last told of. */
        this.ids = "";
        this.text = new TextSize({
            steady: (change, y) => this.fronts.reduce((change, tab) => () => tab.steady(change, y), change)(),
            magnify: (by, y) => this.fronts.forEach((tab) => tab.magnify(by, y)),
            keep: (size) => win.keepTextSize(size),
        });

        this.drops = new Drops(this);
        this.sessions = new SessionsElement(this.places, this.drops, () => [...this.panes.map(({bar}) => bar), this.pages]);
        this.ports = new PickerElement("Forwarded ports", () => this.places.portChoices(), {box: false});
        this.ports.id = "ports";
        /** How much of the window is the first pane's, if there are two. */
        this.at = Number(localStorage.getItem(AT)) || 0.5;
        this.divider = divider((at) => this.divideAt(at));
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
            newTab: () => this.act("newTab"),
            newMenu: (e) => this.newMenu.showAt(e.clientX, e.clientY),
            find: () => this.act("find"),
            star: () => this.act("star"),
            host: () => this.act("hostColor"),
        }, win.frame);
        onTold("show", (id) => {
            const tab = this.showing(id);
            if (tab) this.show(tab);
        });
        onTold("offer", (tab) => {
            const ours = tab && this.front && sameHost(parsePlace(tab.place), this.front.place); // another host's gets a window
            const over = ours && (this.panes.findLast(({bar}) => tab.x > bar.offsetLeft) ?? this.panes[0]);
            for (const pane of this.panes) pane.strip.offer(ours && pane === over ? tab : null);
        });
        onTold("dragged", (at) => this.panes.find(({strip}) => strip.drag && !strip.drag.guest)?.strip.dragged(at));
        onTold("take", (place) => {
            const pane = this.panes.find(({strip}) => strip.offered !== undefined);
            this.open(parsePlace(place), pane?.strip.offered, pane);
        });
        onTold("action", (name) => this.act(name));
        // A click, or Tab, goes to the other pane too.
        for (const type of ["pointerdown", "focusin"]) this.pages.addEventListener(type, (e) => {
            const tab = this.fronts.find((t) => t.el.contains(/** @type {Node} */ (e.target)));
            if (tab) this.show(tab, false);
        }, true);
    }

    newPane() {
        const {win, places, sessions} = this;
        /** @type {TabStripElement<Tab>} */
        const strip = new TabStripElement({
            show: (tab) => this.show(tab),
            close: (tab) => this.close(tab),
            move: (tab, to) => this.move(tab, to),
            picture: win.picture,
            drags: win.drags,
            carry: (tab, at) => win.carry(tab?.movable && at ? {place: tab.place, label: tab.label, ...at} : null),
            moveOut: (tab, at) => {
                this.moveOut(tab, (place) => win.carry({place, label: tab.label, ...at, dropped: true}));
                this.update(this.front ?? tab);
            },
            over: (tab, e, held, out, from) => this.drops.over({label: tab.label, tab, from}, e, held, out),
            shown: () => this.drops.shown,
            drop: (tab, from) => {
                this.drops.drop({label: tab.label, tab, from});
                this.update(this.front ?? tab); // now: the strip has let go of it
            },
            off: () => this.drops.clear(),
            only: () => this.tabs.length < 2,
            menu: (tab, e) => {
                this.menuTab = tab;
                this.tabMenu.showAt(e.clientX, e.clientY);
            },
        }, tip("Close tab", keyFor("closeTab")));
        const bar = new TabbarElement(strip, places, sessions, {
            newTab: () => {
                if (pane.front) this.actions.run("newTab", pane.front);
            },
            newMenu: (e) => {
                if (pane.front) this.show(pane.front);
                this.newMenu.showAt(e.clientX, e.clientY);
            },
        }, win.frame);
        const pane = new WindowPane(strip, bar);
        return pane;
    }

    start() {
        const {popup, frame} = this.win;
        const root = document.documentElement.classList;
        takeLook(frame, () => {
            seen();
            for (const {bar} of this.panes) bar.requestUpdate();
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
        document.body.append(this.nav, this.sessions, this.ports, this.menu, this.tabMenu, this.newMenu, this.textMenu);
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
        this.settleLayout();
    }

    /** Whether it may be split, and have a sidebar: an experiment. */
    get divides() {
        return trying("panes");
    }

    /** Has the sidebar there, or not; and one pane, if there can't be two. */
    settleLayout() {
        document.documentElement.classList.toggle("trying-layout", this.divides);
        this.sessions.settle();
        if (this.divides) return;
        for (const tab of this.tabs.filter((t) => t.from)) this.remove(tab);
        if (this.split) this.join();
    }

    /** Has all tabs in one pane. */
    join() {
        const {pane, tabs, front} = this;
        if (!pane) return;
        for (const t of this.fronts) if (t !== front) t.setFront(false);
        pane.tabs = tabs;
        this.panes = [pane];
    }

    /** @param {number} at how much of the window is the first pane's; 0: half of it */
    divideAt(at) {
        const least = Math.min(0.5, LEAST / this.pages.clientWidth);
        this.at = at ? Math.max(least, Math.min(1 - least, at)) : 0.5;
        localStorage.setItem(AT, String(this.at));
        document.documentElement.style.setProperty("--at", String(this.at));
    }

    /**
     * Puts what was dragged where it was let go of, in front.
     * @param {import("./drops.js").Dragged} what
     * @param {WindowPane | undefined} pane not the tab's own
     * @param {number} [at] among those there; not said: after them
     */
    take({tab, row, from}, pane, at) {
        const look = from && lookOf(from);
        if (tab) {
            this.takeOut(tab);
            pane?.insert(tab, at);
        } else tab = this.add(this.places.sessionPlace(this.places.sessions?.find((s) => s.id === row?.id) ?? {id: row?.id ?? ""}), at, pane);
        this.show(tab);
        if (look) this.land(tab.place.session ?? "", look);
    }

    /**
     * Has the tab of a session that's come here go to its place from where it was.
     * @param {string} id
     * @param {import("./piece.js").Look} from
     */
    land(id, from) {
        const tab = this.tabs.find((t) => t.place.session === id);
        if (!tab || !this.front) return; // it's in another window
        this.update(this.front); // now, for it to be in its strip
        this.paneOf(tab)?.strip.leap(tab, from);
    }

    /**
     * Shows something of a tab's in the other pane, or in place of the same
     * if that's shown. Without the focus, that stays where it was.
     * @param {import("./tab.js").Tab} tab
     * @param {import("./panel.js").Content} content
     * @param {boolean} focus
     */
    beside(tab, content, focus) {
        const {front} = this;
        let view = this.tabs.find((t) => t instanceof ViewTab ? t.has(content, tab) : false);
        if (view instanceof ViewTab) {
            view.fill(content);
        } else {
            view = new ViewTab(content, tab);
            const own = this.paneOf(tab), other = this.panes.find((pane) => pane !== own) ?? this.addPane();
            other.insert(view);
            this.pages.append(view.el);
        }
        this.show(view, focus);
        if (!focus && front && this.fronts.includes(front)) this.show(front, false);
        this.changed();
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

    /** Whether it has a session to leave. @param {Tab} tab */
    canPutAside(tab) {
        return tab.attached;
    }

    /** @param {Tab} tab */
    putAside(tab) {
        this.actions.run("detach", tab);
    }

    /**
     * The browser's own menu is only for where one types: the rest of it is
     * for web pages. A Mac's is for selected text too, as it has more for that.
     * Elsewhere there's the window's, or none.
     * @param {MouseEvent} e
     */
    contextMenu(e) {
        const target = /** @type {Element} */ (e.target);
        const text = target.closest("rag-console, rag-file, rag-variables, rag-agent") && selectedIn(target);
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
        if (!tab || !el.closest("rag-console .cells, rag-agent")) return [];
        const link = el.closest("a.link");
        if (link instanceof HTMLAnchorElement) return link.protocol === "file:" ? this.fileItems(tab, link.href) : this.addressItems(tab, link.href);
        if (!(tab instanceof ConsoleTab)) return [];
        const command = el.closest(".command");
        const c = command instanceof HTMLElement && tab.session.find(Number(command.dataset.id));
        return [
            ...c ? [{text: "Copy command and output", run: () => void tab.view.copy(c)}] : [],
            ...c ? [{text: "Add shortcut…", run: () => void this.star(tab, tab.short(c.dir), c.input)}] : [],
            ...c && this.divides && !c.output.screen ? [{text: "Open output in tab", run: () => this.showOutput(tab, c)}] : [],
            ...this.actions.menu([["find"]], tab),
        ];
    }

    /**
     * Opens a tab, in front; or on another host, a window.
     * @param {Place} place
     * @param {number} [at] among those of its pane
     * @param {WindowPane} [pane] if not that with the focus, and if it's still there
     */
    open(place, at, pane) {
        if (this.front && !sameHost(place, this.front.place)) this.win.open(place);
        else this.show(this.add(place, at, this.panes.find((p) => p === pane)));
    }

    /**
     * Puts a tab in front.
     * @param {Tab} tab
     * @param {boolean} [focus]
     */
    show(tab, focus) {
        if (tab === this.front) return;
        super.show(tab, focus);
        this.nav.close();
        this.nav.tab = tab;
    }

    /** @param {Tab} front */
    update(front) {
        super.update(front);
        const {tabs, panes, split, nav} = this;
        document.documentElement.classList.toggle("split", split);
        for (const bar of document.querySelectorAll("rag-tabbar")) if (!panes.some((pane) => pane.bar === bar)) bar.remove();
        // Each before the next, and the last before the address; those that are stay as they are.
        panes.reduceRight((/** @type {Element} */ next, {bar}) => {
            if (bar.nextElementSibling !== next) next.before(bar);
            return bar;
        }, nav);
        if (!split) this.divider.remove();
        else if (!this.divider.isConnected) this.pages.append(this.divider);
        panes.forEach((pane, i) => {
            const {strip, bar} = pane;
            strip.tabs = pane.tabs.filter((t) => !t.id || !this.leaves(t.id)); // it goes once the host has said
            strip.front = pane.front;
            strip.requestUpdate();
            bar.classList.toggle("aside", pane !== this.pane);
            bar.requestUpdate();
            for (const t of pane.tabs) t.el.classList.toggle("second", i === 1);
        });
        nav.requestUpdate();
        this.sessions.requestUpdate();
        this.ports.requestUpdate();
        if (!this.places.ports.length) this.ports.hidePopover(); // with its button
        const ids = tabs.map((t) => t.id).filter(Boolean).join(",");
        if (ids !== this.ids) this.win.showing(ids.split(","));
        this.ids = ids;
    }

    /**
     * Closes a tab, as the user asked: its shell ends soon, unless it's
     * opened again.
     * @param {Tab} tab
     */
    close(tab) {
        const {place, folder, unused} = tab;
        if (!this.without(tab).length) {
            tab.bye(); // it's the tab they close, though the window goes too: see keepSessions
            return this.win.close();
        }
        const pane = this.paneOf(tab), at = pane?.tabs.indexOf(tab);
        this.remove(tab);
        if (!unused) this.toast.show(`Closed ${folder}`, {text: "Reopen", run: () => this.open(place, at, pane)});
    }

    /**
     * A tab's session has ended, or been left: the tab goes, and with the
     * last, the window.
     * @param {Tab} tab
     */
    ended(tab) {
        if (!this.without(tab).length) return this.win.close();
        if (tab.leaving) this.toast.show(`Detached from ${tab.folder}: its session is still running`);
        this.remove(tab);
    }

    /**
     * Beside what links to it.
     * @param {Tab} tab
     * @param {string} uri
     * @param {Promise<import("../console/file-tab.js").File>} file
     */
    showFile(tab, uri, file) {
        tab.openPanel(new FileElement(uri, file), false);
    }

    /** What's typed goes on to the console. @param {ConsoleTab} tab @param {import("../console/scroller.js").Command} c */
    showOutput(tab, c) {
        tab.openPanel(new OutputElement(tab.session, c), false);
        tab.focus();
    }

    /**
     * What can be done with a file a link names: what it opens in,
     * with what a click does first.
     * @param {Tab} tab
     * @param {string} uri
     * @returns {(import("../ui/menu.js").MenuItem | null)[]}
     */
    fileItems(tab, uri) {
        const {[tab.opener(uri)]: first, ...others} = {
            app: Boolean(tab.about.desktop) && {text: "Open", run: () => tab.openFile(uri, "app")},
            editor: Boolean(tab.editor) && {text: `Open in ${tab.editor}`, run: () => tab.openFile(uri, "editor")},
            panel: {text: this.divides ? "Open in tab" : "Open in side panel", run: () => tab.openFile(uri, "panel")},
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
     * @param {number} to among those of its pane
     */
    move(tab, to) {
        const pane = this.paneOf(tab);
        pane?.take(tab);
        pane?.insert(tab, to);
        this.update(this.front ?? tab); // now: the strip has let go of it
    }

    /**
     * A tab, to another window, which attaches to its session.
     * @param {Tab} tab
     * @param {(place: Place) => void} to one of its own
     */
    moveOut(tab, to = this.win.open) {
        if (!this.without(tab).length || !tab.movable) return;
        to(tab.place);
        this.remove(tab);
    }

    /**
     * What can be done to a tab: the one in front, or whose menu it is.
     * @type {Actions<Tab>}
     */
    actions = new Actions({
        ...this.doings,
        newTab: {run: (tab) => this.open(beside(tab.place, {dir: tab.dir}), undefined, this.paneOf(tab))},
        // Where windows open; in the same folder, if that's where it is.
        newWindow: {
            run: (tab) => {
                const usual = this.places.usual();
                this.win.open(sameHost(tab.place, usual) ? beside(tab.place, {dir: tab.dir}) : usual);
            },
        },
        // Those with no session to leave, or that have lost theirs, only close.
        detachWindow: {
            run: () => {
                for (const tab of [...this.tabs]) {
                    if (tab.attached) tab.detach();
                    else this.remove(tab);
                }
            },
            can: () => this.tabs.some((t) => t.attached),
        },
        attachAll: {run: (tab) => this.open(beside(tab.place, {session: ALL})), can: () => this.places.detached.length > 0},
        previousDir: onConsole({run: ({session}) => session.move(true), can: ({session}) => session.back && !session.running}),
        nextDir: onConsole({run: ({session}) => session.move(false), can: ({session}) => session.forward && !session.running}),
        sidebar: {run: () => this.sessions.toggle(), offered: () => this.divides, title: () => this.sessions.docked ? "Hide sidebar" : "Show sidebar"},
        address: {run: () => this.nav.editNext()},
        star: {
            run: (tab) => void this.star(tab, tab.short(tab.dir)),
            can: (tab) => canStar(tab),
            title: (tab) => shortcutTo(this.places.at, tab.short(tab.dir)) && "Edit shortcut…",
        },
        hostColor: {run: () => void showHost(this.nav.host, this.places.host || "This computer", this.places.at)},
        largerText: {run: () => this.text.by(1)},
        smallerText: {run: () => this.text.by(-1)},
        usualText: {run: () => this.text.reset(), can: () => this.text.changed},
        nextTab: {run: (tab) => this.step(tab, 1), can: () => this.tabs.length > 1},
        previousTab: {run: (tab) => this.step(tab, -1), can: () => this.tabs.length > 1},
        moveOut: {run: (tab) => this.moveOut(tab), can: (tab) => this.without(tab).length > 0 && tab.movable},
        closeTab: {run: (tab) => this.close(tab)},
        closeOthers: {
            run: (tab) => {
                this.show(tab);
                for (const other of [...this.tabs]) if (other !== tab && other !== tab.from) this.remove(other);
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

/** The text selected, if any of it's in an element. @param {Element} el */
function selectedIn(el) {
    const selection = getSelection();
    return selection && !selection.isCollapsed && selection.containsNode(el, true) ? selection.toString() : "";
}

/**
 * What's between the panes, to size them by.
 * @param {(at: number) => void} divide at so much of it; 0: in the middle
 */
function divider(divide) {
    const el = document.createElement("div");
    el.className = "divider";
    el.role = "separator";
    el.ariaLabel = "Split";
    el.addEventListener("pointerdown", (e) => {
        if (e.button !== 0) return;
        e.preventDefault(); // the focus stays
        drag(e, {
            move(e) {
                const {left, width} = /** @type {Element} */ (el.parentElement).getBoundingClientRect();
                divide((e.clientX - left) / width);
            },
            done() {},
        }, 0);
    });
    el.addEventListener("dblclick", () => divide(0));
    return el;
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
