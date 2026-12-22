// Writes the key tables in docs/2-design/keyboard.md from src/keymap.js, and
// a Mac's menu bar from src/actions.js: npm run keymap. test/keymap.test.js
// checks they're current.
import {readFileSync, writeFileSync} from "node:fs";
import {ACTIONS, MENU_BAR} from "../src/actions.js";
import {CONTEXTS, KEYMAP, entryFor, keysFor} from "../src/keymap.js";
import {parse, show} from "../src/keys.js";
import {titleCase} from "../src/platform.js";

export const DOC = new URL("../../docs/2-design/keyboard.md", import.meta.url);
export const BAR = new URL("../../cmd/console/app/menubar.json", import.meta.url);
const BEGIN = "<!-- keymap: written by `npm run keymap` from web/src/keymap.js -->";
const END = "<!-- /keymap -->";

/** The doc's tables, one for each context. */
export function render() {
    /** @param {string[]} keys @param {boolean} mac */
    const cell = (keys, mac) => keys.map((k) => `\`${show(k, mac)}\``).join(", ");
    return Object.entries(KEYMAP).map(([context, entries]) => [
        `### ${CONTEXTS[/** @type {import("../src/keymap.js").Context} */ (context)]}`,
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
    /** @param {import("../src/actions.js").ActionName} name */
    const item = (name) => {
        const entry = entryFor(name);
        const {parts, named} = parse(entry ? keysFor(entry, true)[0] : "");
        const mods = parts.map((m) => (m === "Mod" ? "CmdOrCtrl" : m));
        return {action: name, title: titleCase(ACTIONS[name].title), ...(entry ? {key: [...mods, named.toUpperCase()].join("+")} : {})};
    };
    const bar = MENU_BAR.map(({title, groups}) => ({title, items: groups.flatMap((names, i) => [...(i ? [null] : []), ...names.map(item)])}));
    return `${JSON.stringify(bar, null, 2)}\n`;
}

if (import.meta.url === `file://${process.argv[1]}`) {
    writeFileSync(DOC, replaceTables(readFileSync(DOC, "utf8")));
    writeFileSync(BAR, menuBar());
}
