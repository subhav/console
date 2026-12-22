// Writes the key tables in docs/2-design/keyboard.md from src/keymap.js:
// npm run keymap. test/keymap.test.js checks the doc is current.
import {readFileSync, writeFileSync} from "node:fs";
import {CONTEXTS, KEYMAP, keysFor} from "../src/keymap.js";
import {show} from "../src/keys.js";

export const DOC = new URL("../../docs/2-design/keyboard.md", import.meta.url);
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

if (import.meta.url === `file://${process.argv[1]}`) {
    writeFileSync(DOC, replaceTables(readFileSync(DOC, "utf8")));
}
