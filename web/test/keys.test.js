import {test} from "node:test";
import assert from "node:assert/strict";
import {matches} from "../src/ui/keys.js";

/** @param {string} key @param {Partial<KeyboardEvent>} [mods] */
const ev = (key, mods = {}) => ({key, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...mods});

test("plain keys need no modifiers", () => {
    assert.ok(matches(ev("j"), "j"));
    assert.ok(!matches(ev("j", {ctrlKey: true}), "j"));
    assert.ok(matches(ev(" "), "Space"));
    assert.ok(!matches(ev(" ", {shiftKey: true}), "Space"));
    assert.ok(matches(ev(" ", {shiftKey: true}), "Shift-Space"));
});

test("a character says whether Shift was down", () => {
    assert.ok(matches(ev("G", {shiftKey: true}), "G"));
    assert.ok(!matches(ev("g", {shiftKey: false}), "G"));
    assert.ok(matches(ev("/"), "/"));
});

test("Ctrl with a letter ignores the letter's case", () => {
    assert.ok(matches(ev("l", {ctrlKey: true}), "Ctrl-l"));
    assert.ok(matches(ev("L", {ctrlKey: true}), "Ctrl-l"));
    assert.ok(!matches(ev("l", {ctrlKey: true, altKey: true}), "Ctrl-l"));
    assert.ok(!matches(ev("l", {metaKey: true}), "Ctrl-l"));
});

test("Mod is Cmd on a Mac and Ctrl elsewhere", () => {
    assert.ok(matches(ev("f", {ctrlKey: true}), "Mod-f", false));
    assert.ok(!matches(ev("f", {metaKey: true}), "Mod-f", false));
    assert.ok(matches(ev("f", {metaKey: true}), "Mod-f", true));
    assert.ok(!matches(ev("f", {ctrlKey: true}), "Mod-f", true));
    assert.ok(!matches(ev("f"), "Mod-f", true));
});

test("with Ctrl, Shift counts for a letter too", () => {
    assert.ok(matches(ev("C", {ctrlKey: true, shiftKey: true}), "Ctrl-Shift-c"));
    assert.ok(!matches(ev("c", {ctrlKey: true}), "Ctrl-Shift-c"));
    assert.ok(!matches(ev("C", {ctrlKey: true, shiftKey: true}), "Ctrl-c"));
    assert.ok(matches(ev("G", {metaKey: true, shiftKey: true}), "Mod-Shift-g", true));
});

test("a digit with Shift is the key it's on", () => {
    const one = ev("!", {code: "Digit1", ctrlKey: true, shiftKey: true});
    assert.ok(matches(one, "Ctrl-Shift-1"));
    assert.ok(!matches(one, "Ctrl-1"));
    assert.ok(!matches(one, "Ctrl-Shift-2"));
    assert.ok(!matches(ev("!", {code: "Digit1", shiftKey: true}), "1"));
});

test("named keys check Shift", () => {
    assert.ok(matches(ev("ArrowLeft"), "ArrowLeft"));
    assert.ok(!matches(ev("ArrowLeft", {shiftKey: true}), "ArrowLeft"));
    assert.ok(matches(ev("ArrowLeft", {shiftKey: true}), "Shift-ArrowLeft"));
    assert.ok(matches(ev("ArrowUp", {ctrlKey: true}), "Ctrl-ArrowUp"));
    assert.ok(matches(ev("\\", {ctrlKey: true}), "Ctrl-\\"));
});
