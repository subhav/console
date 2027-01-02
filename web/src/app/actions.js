/**
 * What the user can have the UI do, in one table: its menus, its palette and
 * a Mac's menu bar are made of it. They're called actions, as a command here
 * is a shell's.
 *
 * What's listed here is only what they're called, and where. Their keys are
 * in app-keymap.js, by the same names; what they do is up to the page: page.js
 * gives a Doing for each that a browser's tab has too, and app-window.js for
 * the rest.
 *
 * To add one: name it here, put it in a menu if it belongs in one, and do it
 * in one of those. `npm run keymap` writes the Mac's menu bar.
 *
 * @typedef {import("../ui/menu.js").MenuItem} MenuItem
 * @typedef {import("../ui/choices.js").Choice} Choice
 */
import {firstKey, keyFor} from "./app-keymap.js";
import {menuText} from "../ui/platform.js";

/**
 * Each action's title, as Windows' menus have it (see menuText), and more
 * about it, if that doesn't say it all; in the palette's order.
 * @satisfies {Record<string, {title: string, about?: string}>}
 */
export const ACTIONS = {
    newTab: {title: "New tab"},
    newWindow: {title: "New window"},
    newAgentTab: {title: "New agent tab", about: "A coding agent, in this folder"},
    detach: {title: "Detach session", about: "Close it here, and leave the session running"},
    detachWindow: {title: "Detach window", about: "Close it, and leave its sessions running"},
    attachAll: {title: "Attach all detached sessions", about: "Each in a tab"},
    address: {title: "Go to folder…"},
    star: {title: "Add shortcut…", about: "To this folder"},
    hostColor: {title: "Host color…", about: "To know this one by"},
    previousDir: {title: "Previous folder"},
    nextDir: {title: "Next folder"},
    sidebar: {title: "Show or hide sidebar"},
    find: {title: "Find…"},
    stop: {title: "Stop the running command"},
    variables: {title: "Show or hide variables"},
    refer: {title: "Copy session for an agent", about: "A reference, with which one on this host can read what you ran"},
    largerText: {title: "Larger text"},
    smallerText: {title: "Smaller text"},
    usualText: {title: "Reset text size"},
    nextTab: {title: "Next tab"},
    previousTab: {title: "Previous tab"},
    moveOut: {title: "Move to new window"},
    closeTab: {title: "Close tab"},
    closeOthers: {title: "Close other tabs"},
    palette: {title: "Command palette…"},
    settings: {title: "Settings"},
    keys: {title: "Keyboard shortcuts"},
    phones: {title: "Phones…", about: "Use the console from one"},
    about: {title: "About Raggedy Console"},
};

/** @typedef {keyof typeof ACTIONS} ActionName */

/**
 * The menus: which actions, in groups.
 * @satisfies {Record<string, ActionName[][]>}
 */
export const MENUS = {
    window: [["newTab", "newAgentTab", "newWindow"], ["previousDir", "nextDir"], ["palette"], ["detach", "detachWindow", "attachAll"], ["find", "variables", "sidebar"], ["settings", "keys", "about"]],
    new: [["newTab", "newAgentTab", "newWindow"]], // the new tab button's, with the host's shells under them
    tab: [["newTab", "moveOut"], ["detach"], ["closeTab", "closeOthers"]],
};

/**
 * What a Mac's menu bar has of ours, beside the system's own (see
 * native_darwin.go).
 * @type {{title: string, groups: ActionName[][]}[]}
 */
export const MENU_BAR = [
    {title: "Raggedy Console", groups: [["settings"]]}, // after About
    {title: "Shell", groups: [["newWindow", "newTab"], ["palette", "address"], ["detach", "detachWindow", "attachAll"], ["closeTab"]]}, // as Terminal has it
    {title: "View", groups: [["find", "variables"], ["largerText", "smallerText", "usualText"]]},
    {title: "Help", groups: [["keys"]]},
];

/**
 * How an action is done, to a tab or whatever else it's asked of.
 * @template T
 * @typedef {object} Doing
 * @property {(on: T) => void} run
 * @property {(on: T) => boolean} [can] whether it can be now; if not given, always
 * @property {() => boolean} [offered] whether there is such an action, for one that's an experiment
 * @property {(on: T) => string | undefined} [title] what it's called now, if that changes
 */

/**
 * The actions a window has.
 * @template T
 */
export class Actions {
    /** @param {Partial<Record<ActionName, Doing<T>>>} doings */
    constructor(doings) {
        this.doings = doings;
    }

    /** Whether it can be done now. @param {ActionName} name @param {T} on */
    can(name, on) {
        const doing = this.doings[name];
        return doing !== undefined && this.offered(name) && (doing.can?.(on) ?? true);
    }

    /** @param {ActionName} name */
    offered(name) {
        return this.doings[name]?.offered?.() ?? true;
    }

    /** Does one, if it can be done. @param {ActionName} name @param {T} on */
    run(name, on) {
        if (this.can(name, on)) this.doings[name]?.run(on);
    }

    /**
     * A menu's items.
     * @param {ActionName[][]} groups
     * @param {T} on
     * @returns {(MenuItem | null)[]}
     */
    menu(groups, on) {
        return groups.flatMap((names, i) => [...i ? [null] : [], ...names.filter((name) => this.offered(name)).map((name) => ({
            text: this.title(name, on),
            key: firstKey(name),
            disabled: !this.can(name, on),
            run: () => this.run(name, on),
        }))]);
    }

    /**
     * What the palette offers: all that can be done now, but opening it.
     * @param {T} on
     * @returns {Choice[]}
     */
    choices(on) {
        const names = /** @type {ActionName[]} */ (Object.keys(ACTIONS));
        return names.filter((name) => name !== "palette" && this.can(name, on)).map((name) => {
            const {about} = /** @type {{about?: string}} */ (ACTIONS[name]);
            return {text: menuText(this.title(name, on)), detail: keyFor(name) || about, run: () => this.run(name, on)};
        });
    }

    /** @param {ActionName} name @param {T} on */
    title(name, on) {
        return this.doings[name]?.title?.(on) ?? ACTIONS[name].title;
    }
}
