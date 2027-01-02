import {test} from "node:test";
import assert from "node:assert/strict";
import {matchOffsets} from "../src/console/find.js";

test("lowercase queries ignore case", () => {
    assert.deepEqual(matchOffsets("Needle needle NEEDLE", "needle"), [0, 7, 14]);
});

test("a capital makes case matter", () => {
    assert.deepEqual(matchOffsets("Needle needle NEEDLE", "Needle"), [0]);
});

test("matches don't overlap", () => {
    assert.deepEqual(matchOffsets("aaaa", "aa"), [0, 2]);
});

test("stops at max", () => {
    assert.deepEqual(matchOffsets("x x x x", "x", 2), [0, 2]);
});

test("an empty query matches nothing", () => {
    assert.deepEqual(matchOffsets("abc", ""), []);
});
