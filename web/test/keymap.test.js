import {test} from "node:test";
import assert from "node:assert/strict";
import {KEYMAP, bindings, keysFor} from "../src/keymap.js";
import {menuKey, nativeKey, show} from "../src/keys.js";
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
    assert.equal(bindings("find", {next: run, previous: run, widen: run, close: run}, false).length, 6);
    assert.throws(() => bindings("find", {next: run, previous: run, widen: run}, false), /close is not implemented/);
    assert.throws(() => bindings("find", {next: run, previous: run, widen: run, close: run, other: run}, false), /other is not in the table/);
});

test("keys read as people write them", () => {
    assert.equal(show("Ctrl-Shift-f", false), "Ctrl-Shift-F");
    assert.equal(show("Mod-ArrowUp", true), "Cmd-↑");
    assert.equal(show("Alt-Backspace", true), "Option-Backspace");
    assert.equal(show("G", false), "G");
    assert.equal(show("g", false), "g");
    assert.equal(menuKey("Mod-Shift-p", false), "Ctrl+Shift+P");
    assert.equal(menuKey("Mod-Shift-p", true), "⇧⌘P");
    assert.equal(nativeKey("Mod-Shift-p"), "CmdOrCtrl+Shift+P");
    assert.equal(nativeKey("Alt-ArrowLeft"), "Alt+Left");
});
