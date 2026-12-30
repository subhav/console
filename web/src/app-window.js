/**
 * The app's window: tabs of consoles, all on one host, under a strip of them
 * and a bar about the one in front. In a window of the app's own, whichever of
 * those the platform has on top is its title bar, which the page draws. A
 * browser's app window has one already.
 */
import {Actions, MENUS} from "./actions.js";
import {ALL, appURL, beside, inApp, localPlace, placeOf, sameHost} from "./app.js";
import {ConsoleTab} from "./console-tab.js";
import {drag} from "./drag.js";
import {Drops} from "./drops.js";
import {FileElement} from "./file-panel.js";
import {bindings} from "./keymap.js";
import {MenuElement} from "./menu.js";
import {NavElement} from "./nav.js";
import {takeLook} from "./look.js";
import {fileAt} from "./opening.js";
import {OutputElement} from "./output-view.js";
import {Page, onConsole} from "./page.js";
import {lookOf} from "./piece.js";
import {PickerElement} from "./picker.js";
import {platform} from "./platform.js";
import {settings, trying} from "./settings-file.js";
import {SessionsElement} from "./sidebar.js";
import {TabBarElement} from "./tab-bar.js";
import {TabStripElement} from "./tab-strip.js";
import {TextSize} from "./text-size.js";
import {moveByTitleBar} from "./title-bar.js";
import {ViewTab} from "./view-tab.js";
import {onTold} from "./window.js";

/** @typedef {import("./app.js").Place} Place */
/** @typedef {import("./page.js").Tab} Tab */

/** Where the browser's own menu is of use, as it can paste: where one types, and a program's screen, as xterm.js has it do. */
const TYPED = "input, textarea, .cm-content, .xterm";

/** Where how the window is split is kept; and the least of it that a half has, in px. */
const AT = "split-at", LEAST = 200;

/** The edges a window with no frame of its own is sized by. */
const EDGES = ["n", "ne", "e", "se", "s", "sw", "w", "nw"];

export class AppWindow extends Page {
    /** @param {import("./window.js").ConsoleWindow} win */
    constructor(win) {
        super(win);
        /** The sessions the window was last told of. */
        this.ids = "";
        this.text = new TextSize({
            steady: (change, y) => this.fronts.reduce((change, tab) => tab ? () => tab.steady(change, y) : change, change)(),
            magnify: (by, y) => this.fronts.forEach((tab) => tab?.magnify(by, y)),
            keep: (size) => win.keepTextSize(size),
        });

        this.drops = new Drops(this);
        this.sessions = new SessionsElement(this.places, this.drops, () => [...this.halves.map(({bar}) => bar), this.pages]);
        this.ports = new PickerElement("Forwarded ports", () => this.places.portChoices(), {box: false});
        this.ports.id = "ports";
        /** What the tabs in each half of the window are in. The second is there while there are two. */
        this.halves = [this.half(), this.half()];
        /** How much of it is the first half's. */
        this.at = Number(localStorage.getItem(AT)) || 0.5;
        this.divider = divider((at) => this.divideAt(at));
        /** @type {Tab | undefined} whose menu it is */
        this.menuTab = undefined;
        this.tabMenu = new MenuElement(() => this.menuTab ? this.actions.menu(MENUS.tab, this.menuTab) : []);
        this.newMenu = new MenuElement(() => {
            if (!this.front) return [];
            const shells = this.shellItems(this.front);
            return [...this.actions.menu(MENUS.new, this.front), ...shells.length ? [null, ...shells] : []];
        });
        /** @type {(import("./menu.js").MenuItem | null)[]} what can be done with what was right-clicked in a console or a panel */
        this.textItems = [];
        this.textMenu = new MenuElement(() => this.textItems);
        this.menu = new MenuElement(() => this.front ? this.actions.menu(MENUS.window, this.front) : []);
        this.nav = new NavElement(this.menu, this.places, this.sessions, this.ports, {
            newTab: () => this.act("newTab"),
            newMenu: (e) => this.newMenu.showAt(e.clientX, e.clientY),
            find: () => this.act("find"),
        }, win.frame);
        onTold("show", (id) => {
            const tab = this.showing(id);
            if (tab) this.show(tab);
        });
        onTold("offer", (tab) => {
            const ours = tab && this.front && sameHost(placeOf(tab.place), this.front.place); // another host's gets a window
            const half = ours && this.split && tab.x > this.halves[1].bar.offsetLeft ? 1 : 0;
            this.halves.forEach(({strip}, i) => strip.offer(ours && i === half ? tab : null));
        });
        onTold("dragged", (at) => this.halves.find(({strip}) => strip.drag && !strip.drag.guest)?.strip.dragged(at));
        onTold("take", (place) => {
            const half = Math.max(0, this.halves.findIndex(({strip}) => strip.offered !== undefined));
            this.open(placeOf(place), this.halves[half].strip.offered, half);
        });
        onTold("action", (name) => this.act(name));
        // A click, or Tab, goes to the other half too.
        for (const type of ["pointerdown", "focusin"]) this.pages.addEventListener(type, (e) => {
            const tab = this.fronts.find((t) => t?.el.contains(/** @type {Node} */ (e.target)));
            if (tab) this.show(tab, false);
        }, true);
    }

    /** The strip a half's tabs are in, and the bar that's in, with buttons that open more there. */
    half() {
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
        });
        const bar = new TabBarElement(strip, places, sessions, {
            newTab: () => {
                const tab = this.fronts[this.halves[1]?.bar === bar ? 1 : 0];
                if (tab) this.actions.run("newTab", tab);
            },
            newMenu: (e) => {
                const tab = this.fronts[this.halves[1]?.bar === bar ? 1 : 0];
                if (tab) this.show(tab);
                this.newMenu.showAt(e.clientX, e.clientY);
            },
        }, win.frame);
        return {strip, bar};
    }

    start() {
        const {popup, frame} = this.win;
        const root = document.documentElement.classList;
        takeLook(frame, () => {
            seen();
            for (const {bar} of this.halves) bar.requestUpdate();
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
        if (inApp() === "window") addEventListener("pagehide", () => navigator.sendBeacon(appURL("/bye")));
        this.text.start();
        document.body.append(this.halves[0].bar, this.nav, this.sessions, this.ports, this.menu, this.tabMenu, this.newMenu, this.textMenu);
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

    /** Whether it may have two halves, and a sidebar: an experiment. */
    get divides() {
        return trying("layout");
    }

    /** Has the sidebar there, or not; and one half, if there can't be two. */
    settleLayout() {
        this.sessions.settle();
        if (this.divides) return;
        for (const tab of this.tabs.filter((t) => t.from)) this.remove(tab);
        if (this.split) this.join();
    }

    /** @param {number} at how much of the window is the first half's; 0: half of it */
    divideAt(at) {
        const least = Math.min(0.5, LEAST / this.pages.clientWidth);
        this.at = at ? Math.max(least, Math.min(1 - least, at)) : 0.5;
        localStorage.setItem(AT, String(this.at));
        document.documentElement.style.setProperty("--at", String(this.at));
    }

    /**
     * Puts what was dragged where it was let go of, in front.
     * @param {import("./drops.js").Dragged} what
     * @param {number} [half] or side, if there's one yet; not said: with the rest
     * @param {number} [at] among those there
     */
    take({tab, row, from}, half, at) {
        if (!this.front) return;
        const look = from && lookOf(from);
        const taken = tab ?? this.add(beside(this.front.place, {session: row?.id}));
        if (half !== undefined) this.put(taken, half, at);
        this.show(taken);
        if (look) this.land(taken.place.session ?? "", look);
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
        this.halves[this.split ? tab.half : 0].strip.leap(tab, from);
    }

    /**
     * Moves a tab to a half, or makes one for it on that side, if it's not to be among those there.
     * @param {Tab} tab
     * @param {number} half
     * @param {number} [at] among those there
     */
    put(tab, half, at) {
        const {split} = this;
        const alone = this.of(tab.half).length === 1;
        this.takeOut(tab);
        if (split && alone) half = 0; // it was all its half had, so there's only one now
        if (!split && half === 0 && at === undefined) { // the rest go to the other
            for (const t of this.tabs) t.half = 1;
            this.fronts.unshift(undefined);
        }
        this.insert(tab, half, at);
    }

    /**
     * Shows something of a tab's in the other half, or in place of the same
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
            this.insert(view, 1 - tab.half);
            this.pages.append(view.el);
        }
        this.show(view, focus);
        if (!focus && front && front.half !== view.half) this.show(front, false);
        this.changed();
    }

    /** Whether it has a session to leave. @param {Tab} tab */
    canPutAside(tab) {
        return attached(tab);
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
        if (e.defaultPrevented || target.closest(TYPED) || text && platform === "mac") return;
        e.preventDefault();
        this.textItems = text ? [{text: "Copy", run: () => void this.win.copy(text)}] : this.consoleItems(target);
        if (this.textItems.length) this.textMenu.showAt(e.clientX, e.clientY);
    }

    /**
     * What can be done with a part of a console: a link, or a command.
     * @param {Element} el
     * @returns {(import("./menu.js").MenuItem | null)[]}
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
            ...c && this.divides && !c.output.screen ? [{text: "Open output in tab", run: () => this.showOutput(tab, c)}] : [],
            ...this.actions.menu([["find"]], tab),
        ];
    }

    /**
     * Opens a tab, in front; or on another host, a window.
     * @param {Place} place
     * @param {number} [at] among those of its half
     * @param {number} [half] if not that with the focus
     */
    open(place, at, half) {
        if (this.front && !sameHost(place, this.front.place)) this.win.open(place);
        else this.show(this.add(place, at, this.split ? half : 0));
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
        const {tabs, halves, split, nav} = this;
        document.documentElement.classList.toggle("split", split);
        if (split !== this.divider.isConnected) {
            // Those that were together stay in the strip they're in.
            const stays = tabs.find((t) => t !== front) ?? front;
            if (halves[1 - stays.half].strip.tabs.includes(stays)) halves.reverse();
            if (split) {
                nav.before(...halves.map(({bar}) => bar));
                this.pages.append(this.divider);
            } else {
                halves[1].bar.remove();
                this.divider.remove();
            }
        }
        halves.forEach(({strip, bar}, i) => {
            strip.tabs = this.of(i).filter((t) => !t.id || !this.leaves(t.id)); // it goes once the host has said
            strip.front = this.fronts[i];
            strip.requestUpdate();
            bar.classList.toggle("aside", split && i !== front.half);
            bar.requestUpdate();
        });
        for (const t of tabs) t.el.classList.toggle("second", t.half === 1);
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
        const {half} = tab, at = this.of(half).indexOf(tab);
        this.remove(tab);
        if (!unused) this.toast.show(`Closed ${folder}`, {text: "Reopen", run: () => this.open(place, at, half)});
    }

    /**
     * A tab's session has ended, or been left: the tab goes, and with the
     * last, the window.
     * @param {ConsoleTab} tab
     */
    ended(tab) {
        if (!this.without(tab).length) return this.win.close();
        const {state} = tab.session;
        if (state.is === "lost" && state.detached) this.toast.show(`Detached from ${tab.folder}: its session is still running`);
        this.remove(tab);
    }

    /**
     * Beside what links to it.
     * @param {Tab} tab
     * @param {string} uri
     * @param {Promise<import("./file-tab.js").File>} file
     */
    showFile(tab, uri, file) {
        tab.openPanel(new FileElement(uri, file), false);
    }

    /** What's typed goes on to the console. @param {ConsoleTab} tab @param {import("./scroller.js").Command} c */
    showOutput(tab, c) {
        tab.openPanel(new OutputElement(tab.session, c), false);
        tab.focus();
    }

    /**
     * What can be done with a file a link names: what it opens in,
     * with what a click does first.
     * @param {Tab} tab
     * @param {string} uri
     * @returns {(import("./menu.js").MenuItem | null)[]}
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
     * @returns {(import("./menu.js").MenuItem | null)[]}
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
     * @param {number} to among those of its half
     */
    move(tab, to) {
        this.tabs.splice(this.tabs.indexOf(tab), 1);
        this.insert(tab, tab.half, to);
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
        newTab: {run: (tab) => this.open(beside(tab.place, {dir: tab.dir}), undefined, tab.half)},
        // On this machine; in the same folder, if that's where it is.
        newWindow: {
            run: (tab) => {
                const local = localPlace();
                this.win.open(sameHost(tab.place, local) ? beside(tab.place, {dir: tab.dir}) : local);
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
        previousDir: onConsole({run: ({session}) => session.move(true), can: ({session}) => session.back && !session.running}),
        nextDir: onConsole({run: ({session}) => session.move(false), can: ({session}) => session.forward && !session.running}),
        sidebar: {run: () => this.sessions.toggle(), offered: () => this.divides, title: () => this.sessions.docked ? "Hide sidebar" : "Show sidebar"},
        address: {run: () => this.nav.edit("path")},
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
        return [...super.keys(), ...bindings("window", {
            // One, however long it's held.
            newTab: (e) => void (e.repeat || this.act("newTab")),
            closeTab: (e) => void (e.repeat || this.act("closeTab")),
            nextTab: () => this.act("nextTab"),
            previousTab: () => this.act("previousTab"),
            goToTab: (e) => {
                const tab = tabs[Number(e.key) - 1];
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

/** Whether a tab has a session it can leave. @param {Tab} tab @returns {tab is ConsoleTab} */
function attached(tab) {
    return tab instanceof ConsoleTab && tab.session.ready && Boolean(tab.id);
}

/** The text selected, if any of it's in an element. @param {Element} el */
function selectedIn(el) {
    const selection = getSelection();
    return selection && !selection.isCollapsed && selection.containsNode(el, true) ? selection.toString() : "";
}

/**
 * What's between the halves of the window, to size them by.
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
