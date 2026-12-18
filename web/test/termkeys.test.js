import {test} from "node:test";
import assert from "node:assert/strict";
import {encodeKey} from "../src/termkeys.js";

/**
 * @param {string} key
 * @param {{ctrl?: boolean, alt?: boolean, shift?: boolean, meta?: boolean}} [m]
 */
const enc = (key, m = {}) => encodeKey({key, ctrlKey: !!m.ctrl, altKey: !!m.alt, shiftKey: !!m.shift, metaKey: !!m.meta});

test("keys as a terminal sends them", () => {
    assert.equal(enc("a"), null, "text comes from input events");
    assert.equal(enc("Shift"), null);
    assert.equal(enc("Enter"), "\r");
    assert.equal(enc("Backspace"), "\x7f");
    assert.equal(enc("Backspace", {alt: true}), "\x1b\x7f");
    assert.equal(enc("Tab"), "\t");
    assert.equal(enc("Tab", {shift: true}), "\x1b[Z");
    assert.equal(enc("Escape"), "\x1b");
    assert.equal(enc("ArrowUp"), "\x1b[A");
    assert.equal(encodeKey({key: "ArrowUp", ctrlKey: false, altKey: false, shiftKey: false, metaKey: false}, {appCursor: true}), "\x1bOA");
    assert.equal(encodeKey({key: "End", ctrlKey: false, altKey: false, shiftKey: false, metaKey: false}, {appCursor: true}), "\x1bOF");
    assert.equal(enc("ArrowLeft", {ctrl: true}), "\x1b[1;5D");
    assert.equal(enc("Home"), "\x1b[H");
    assert.equal(enc("Delete"), "\x1b[3~");
    assert.equal(enc("PageDown", {shift: true}), "\x1b[6;2~");
    assert.equal(enc("F1"), "\x1bOP");
    assert.equal(enc("F5"), "\x1b[15~");
    assert.equal(enc("c", {ctrl: true}), "\x03");
    assert.equal(enc("R", {ctrl: true, shift: true}), "\x12");
    assert.equal(enc(" ", {ctrl: true}), "\x00");
    assert.equal(enc("[", {ctrl: true}), "\x1b");
    assert.equal(enc("b", {alt: true}), "\x1bb");
    const mac = (key, m = {}) => encodeKey({key, ctrlKey: !!m.ctrl, altKey: !!m.alt, shiftKey: !!m.shift, metaKey: false}, {mac: true});
    assert.equal(mac("ƒ", {alt: true}), null, "Option types ƒ on a Mac");
    assert.equal(mac("ArrowLeft", {alt: true}), "\x1b[1;3D", "but Option-Left is still a key");
    assert.equal(mac("Backspace", {alt: true}), "\x1b\x7f");
    assert.equal(enc("x", {ctrl: true, alt: true}), "\x1b\x18");
    assert.equal(enc("c", {meta: true}), null, "Cmd is the app's");
    assert.equal(enc("@", {ctrl: true, alt: true}), null, "AltGr types text");
});
