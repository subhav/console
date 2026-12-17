import {test} from "node:test";
import assert from "node:assert/strict";
import {matches} from "../src/keys.js";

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

test("Mod is Ctrl or Cmd", () => {
    assert.ok(matches(ev("f", {ctrlKey: true}), "Mod-f"));
    assert.ok(matches(ev("f", {metaKey: true}), "Mod-f"));
    assert.ok(!matches(ev("f"), "Mod-f"));
    assert.ok(!matches(ev("f", {ctrlKey: true, metaKey: true}), "Mod-f"));
});

test("named keys check Shift", () => {
    assert.ok(matches(ev("ArrowLeft"), "ArrowLeft"));
    assert.ok(!matches(ev("ArrowLeft", {shiftKey: true}), "ArrowLeft"));
    assert.ok(matches(ev("ArrowLeft", {shiftKey: true}), "Shift-ArrowLeft"));
    assert.ok(matches(ev("ArrowUp", {ctrlKey: true}), "Ctrl-ArrowUp"));
    assert.ok(matches(ev("\\", {ctrlKey: true}), "Ctrl-\\"));
});
