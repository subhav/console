// Writes the key tables in notes/keyboard.md from src/console/keymap.js and src/app/app-keymap.js, and
// a Mac's menu bar from src/app/actions.js: npm run keymap. test/keymap.test.js
// checks they're current.
import {readFileSync, writeFileSync} from "node:fs";
import {ACTIONS, MENU_BAR} from "../src/app/actions.js";
import {CONTEXTS, KEYMAP, firstKey} from "../src/app/app-keymap.js";
import {keysFor, nativeKey, show} from "../src/ui/keys.js";
import {titleCase} from "../src/ui/platform.js";

export const DOC = new URL("../../notes/keyboard.md", import.meta.url);
export const BAR = new URL("../../cmd/console/app/menubar.json", import.meta.url);
const BEGIN = "<!-- keymap: written by `npm run keymap` from web/src/console/keymap.js and app-keymap.js -->";
const END = "<!-- /keymap -->";

/** The doc's tables, one for each context. */
export function render() {
    /** @param {string[]} keys @param {boolean} mac */
    const cell = (keys, mac) => keys.map((k) => `\`${show(k, mac)}\``).join(", ");
    return Object.entries(KEYMAP).map(([context, entries]) => [
        `### ${CONTEXTS[/** @type {import("../src/app/app-keymap.js").Context} */ (context)]}`,
        "",
        "| Action | Windows, Linux | Mac |",
        "|---|---|---|",
        ...entries.map((e) => {
            const other = cell(e.keys, false);
            const mac = cell(keysFor(e, true), true);
            return `| ${e.does} | ${other} | ${mac === other ? "same" : mac} |`;
        }),
    ].join("\n")).join("\n\n");
}

/** @param {string} doc */
export function replaceTables(doc) {
    const start = doc.indexOf(BEGIN);
    const end = doc.indexOf(END);
    if (start < 0 || end < start) throw new Error(`keyboard.md needs ${BEGIN} and ${END}`);
    return `${doc.slice(0, start + BEGIN.length)}\n\n${render()}\n\n${doc.slice(end)}`;
}

/** A Mac's menu bar, for native_darwin.go: keys as Wails has them, and null for a line. */
export function menuBar() {
    /** @param {import("../src/app/actions.js").ActionName} name */
    const item = (name) => {
        const key = firstKey(name, true);
        return {action: name, title: titleCase(ACTIONS[name].title), ...(key ? {key: nativeKey(key)} : {})};
    };
    const bar = MENU_BAR.map(({title, groups}) => ({title, items: groups.flatMap((names, i) => [...(i ? [null] : []), ...names.map(item)])}));
    return `${JSON.stringify(bar, null, 2)}\n`;
}

if (import.meta.url === `file://${process.argv[1]}`) {
    writeFileSync(DOC, replaceTables(readFileSync(DOC, "utf8")));
    writeFileSync(BAR, menuBar());
}
