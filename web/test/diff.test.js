import {test} from "node:test";
import assert from "node:assert/strict";
import {diffLines} from "../src/agent/diff.js";

const MARKS = {same: " ", removed: "-", added: "+"};
const diff = (/** @type {string} */ a, /** @type {string} */ b) => diffLines(a, b).map((l) => MARKS[l.is] + l.text).join("\n");

test("a changed line, with a few around it", () => {
    assert.equal(diff("1\n2\n3\n4\nold\n5\n6\n7\n8\n", "1\n2\n3\n4\nnew\n5\n6\n7\n8\n"), " 2\n 3\n 4\n-old\n+new\n 5\n 6\n 7");
});

test("changes apart keep what's between them", () => {
    assert.equal(diff("a\nx\nb\ny\n", "A\nx\nb\nY\n"), "-a\n+A\n x\n b\n-y\n+Y");
});

test("a new file, one that's emptied, and none", () => {
    assert.equal(diff("", "a\n\nb"), "+a\n+\n+b");
    assert.equal(diff("a\n", ""), "-a");
    assert.equal(diff("a\n", "a\n"), " a");
});

test("lines that repeat", () => {
    assert.equal(diff("}\n}\n", "}\n}\n}\n"), " }\n }\n+}");
});

test("much to compare is told as a whole", () => {
    const many = (/** @type {string} */ c) => Array.from({length: 1500}, (_, i) => c + i).join("\n");
    assert.equal(diffLines(many("a"), many("b")).length, 3000);
});
