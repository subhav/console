import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {CHEAT_SHEET, KEYMAP, firstKey} from "../src/app/app-keymap.js";
import {bindings, keysFor, menuKey, nativeKey, show} from "../src/ui/keys.js";
import {ACTIONS, Actions, MENUS} from "../src/app/actions.js";
import {BAR, DOC, menuBar, replaceTables} from "../scripts/keymap.js";

test("keyboard.md shows the keymap as it is (npm run keymap)", () => {
    const doc = readFileSync(DOC, "utf8");
    assert.equal(doc, replaceTables(doc));
});

test("the Mac's menu bar has the actions as they are (npm run keymap)", () => {
    assert.equal(readFileSync(BAR, "utf8"), menuBar());
});

test("menus and the palette are made of the actions there are", () => {
    /** @type {string[]} */
    const done = [];
    const run = (/** @type {string} */ on) => void done.push(on);
    const actions = new Actions({
        newTab: {run},
        detach: {run, can: (on) => on === "attached"},
        variables: {run, title: (on) => `Variables of ${on}`},
        palette: {run},
    });
    assert.deepEqual(actions.menu([["newTab"], ["detach"]], "lost").map((i) => i && [i.text, i.key, i.disabled]),
        [["New tab", "Ctrl-t", false], null, ["Detach session", "", true]]);
    assert.deepEqual(actions.choices("lost").map((c) => c.text), ["New Tab", "Variables of Lost"], "only what can be done");
    assert.match(actions.choices("attached")[1].detail ?? "", /leave the session running/);
    actions.run("detach", "lost");
    actions.run("detach", "attached");
    assert.deepEqual(done, ["attached"]);
    for (const name of Object.values(MENUS).flat(2)) assert.ok(ACTIONS[name], name);
});

test("no key means two things in one context", () => {
    for (const [context, entries] of Object.entries(KEYMAP)) {
        for (const mac of [false, true]) {
            const seen = new Set();
            for (const e of entries) {
                for (const k of keysFor(e, mac)) {
                    assert.ok(!seen.has(k), `${context}: ${k} twice${mac ? " on a Mac" : ""}`);
                    seen.add(k);
                }
            }
        }
    }
});

test("the cheat sheet's actions have keys", () => {
    for (const action of CHEAT_SHEET.flatMap((g) => g.rows.flatMap(([, ...actions]) => actions))) assert.ok(firstKey(action, false), action);
});

test("app keys anywhere don't take a letter with plain Ctrl on a Mac", () => {
    // There, Ctrl-letters are the text system's editing keys.
    for (const e of KEYMAP.everywhere) {
        for (const k of keysFor(e, true)) {
            // Kept on purpose: the terminal's, and Ctrl-J and Ctrl-K between commands.
            if (["Ctrl-c", "Ctrl-\\", "Ctrl-l", "Ctrl-j", "Ctrl-k"].includes(k)) continue;
            assert.ok(!/^Ctrl-.$/.test(k), k);
        }
    }
});

test("bindings needs every action, and only those", () => {
    const run = () => true;
    assert.equal(bindings(KEYMAP.find, {next: run, previous: run, widen: run, close: run}, false).length, 6);
    assert.throws(() => bindings(KEYMAP.find, {next: run, previous: run, widen: run}, false), /close is not implemented/);
    assert.throws(() => bindings(KEYMAP.find, {next: run, previous: run, widen: run, close: run, other: run}, false), /other is not in the table/);
});

test("keys read as people write them", () => {
    assert.equal(show("Ctrl-Shift-f", false), "Ctrl-Shift-F");
    assert.equal(show("Mod-ArrowUp", true), "Cmd-↑");
    assert.equal(show("Alt-Backspace", true), "Option-Backspace");
    assert.equal(show("G", false), "G");
    assert.equal(show("g", false), "g");
    assert.equal(menuKey("Mod-Shift-p", false), "Ctrl+Shift+P");
    assert.equal(menuKey("Mod-Shift-p", true), "⇧⌘P");
    assert.equal(menuKey("g", false), "G");
    assert.equal(menuKey("G", false), "Shift+G");
    assert.equal(nativeKey("Mod-Shift-p"), "CmdOrCtrl+Shift+P");
    assert.equal(nativeKey("Alt-ArrowLeft"), "Alt+Left");
});
