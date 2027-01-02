import {test} from "node:test";
import assert from "node:assert/strict";
import {commandOf, doing, edited, outline, outputOf, summary} from "../src/agent/work.js";

/** @type {(kind: any, title: string, more?: object) => import("../src/agent/conversation.js").Did} */
const did = (kind, title, more = {}) => ({is: "did", call: {toolCallId: title, title, kind}, output: "", ...more});
/** @param {string} text @returns {import("../src/agent/conversation.js").Said} */
const said = (text) => ({is: "said", text});
/** @param {string} text @returns {import("../src/agent/conversation.js").Thought} */
const thought = (text) => ({is: "thought", text});
/** What's shown, with what's folded in brackets. @param {any[]} parts @param {boolean} over */
const shown = (parts, over) => outline(/** @type {any} */ ({parts, over})).map(function name(/** @type {any} */ p) {
    return p.is === "folded" ? `[${p.parts.map(name)}]` : p.is === "did" ? p.call.title : p.text;
}).join(" ");

test("a turn that's over is its answer", () => {
    assert.equal(shown([said("hm"), did("read", "a"), said("so"), did("execute", "b"), said("done"), said("!")], true), "[hm,a,so,b] done !");
    assert.equal(shown([said("yes")], true), "yes");
    assert.equal(shown([thought("hm"), said("yes")], true), "[hm] yes");
    assert.equal(shown([did("execute", "b"), {is: "note", text: "Stopped"}], true), "[b] Stopped");
});

test("one going on is the last it said, and what it asks", () => {
    assert.equal(shown([did("read", "a"), said("so"), did("edit", "b"), did("read", "c"), did("execute", "d")], false), "[a] so [b,c,d]");
    assert.equal(shown([did("fetch", "a", {answer() {}}), did("fetch", "b")], false), "[b] a");
});

test("what it's doing, in a line", () => {
    const of = (/** @type {object} */ turn) => doing(/** @type {any} */ (turn));
    assert.equal(of({parts: []}), "Working…");
    assert.equal(of({parts: [did("execute", "ls")]}), "ls");
    assert.equal(of({parts: [did("execute", "ls", {call: {toolCallId: "a", title: "ls", kind: "execute", status: "completed"}})]}), "Working…");
    assert.equal(of({parts: [did("execute", "ls")], plan: [{content: "Read", status: "completed"}, {content: "Write", status: "in_progress"}]}), "Step 2 of 2: Write");
});

test("the files it changed, by its own edits that went through", () => {
    const edit = (/** @type {string} */ path, /** @type {string | null} */ oldText, /** @type {string} */ newText, status = "completed") =>
        did("edit", path, {call: {toolCallId: path + newText, kind: "edit", status, content: [{type: "diff", path, oldText, newText}]}});
    const files = edited(/** @type {any} */ ({parts: [edit("a", "1\n", "2\n"), edit("b", null, "x\ny\n"), edit("a", "5\n", "5\n6\n"), edit("c", "1", "2", "failed")]}));
    assert.deepEqual(files.map(({path, changes, added, removed}) => [path, changes.length, added, removed]), [["a", 2, 2, 1], ["b", 1, 2, 0]]);
});

test("what was done, in short", () => {
    assert.equal(summary([did("read", "Read a"), did("read", "Read a"), did("read", "Read b"), did("edit", "Edit a"), did("execute", "ls")]), "Read 2 files, edited 1, ran 1 command");
    assert.equal(summary([did("edit", "Edit a"), did("search", "x"), did("search", "y"), did(undefined, "z")]), "Edited 1 file, searched 2 times, did 1 other thing");
    assert.equal(summary([did(undefined, "x", {answered: ""}), did(undefined, "y", {answered: "yes"})]), "Asked 2 questions");
    assert.equal(summary([said("hm")]), "Said more");
    assert.equal(summary([thought("hm")]), "Thought");
    assert.equal(summary([thought("hm"), did("execute", "ls")]), "Ran 1 command");
});

test("a command's output, as text", () => {
    const of = (/** @type {string} */ output, /** @type {any[]} */ content = []) => outputOf({...did("execute", "x"), output, call: {toolCallId: "x", content}});
    assert.equal(of("\x1b[1;31mno\x1b[0m\r\n50%\r100%\nend\n\n"), "no\n100%\nend");
    assert.equal(of("", [{type: "content", content: {type: "text", text: "````console\n```\nhi\n````"}}]), "```\nhi");
    assert.equal(of("", [{type: "content", content: {type: "text", text: "Runs the tests"}}]), "");
});

test("a command is as it was written, without the shell that runs it", () => {
    const of = (/** @type {string} */ title, /** @type {string} */ command) => commandOf(did("execute", title, {call: {toolCallId: "x", title, kind: "execute", rawInput: {command}}}));
    assert.equal(of("go test ./...", "/bin/bash -lc 'go test ./...'"), "go test ./...");
    assert.equal(of("ls", "ls -l"), "ls -l");
    assert.equal(of("bash -c 'ls'", "bash -c 'ls'"), "bash -c 'ls'");
});
