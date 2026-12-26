import {test} from "node:test";
import assert from "node:assert/strict";
import {commandOf, outline, outputOf, summary} from "../src/agent-work.js";

/** @type {(kind: any, title: string, more?: object) => import("../src/agent.js").Did} */
const did = (kind, title, more = {}) => ({is: "did", call: {toolCallId: title, title, kind}, output: "", ...more});
/** @param {string} text @returns {import("../src/agent.js").Said} */
const said = (text) => ({is: "said", text});
/** What's shown, with what's folded in brackets. @param {any[]} parts @param {boolean} over */
const shown = (parts, over) => outline(/** @type {any} */ ({parts, over})).map(function name(/** @type {any} */ p) {
    return p.is === "folded" ? `[${p.parts.map(name)}]` : p.is === "did" ? p.call.title : p.text;
}).join(" ");

test("a turn that's over is its answer", () => {
    assert.equal(shown([said("hm"), did("read", "a"), said("so"), did("execute", "b"), said("done"), said("!")], true), "[hm,a,so,b] done !");
    assert.equal(shown([said("yes")], true), "yes");
    assert.equal(shown([did("execute", "b"), {is: "note", text: "Stopped"}], true), "[b] Stopped");
});

test("one going on is the last it said and did", () => {
    assert.equal(shown([did("read", "a"), said("so"), did("edit", "b"), did("read", "c"), did("execute", "d")], false), "[a] so [c] b d");
    assert.equal(shown(["a", "b", "c", "d", "e"].map((c) => did("execute", c)), false), "[a,b] c d e");
    assert.equal(shown([did("fetch", "a", {options: []}), did("fetch", "b")], false), "[b] a");
});

test("what was done, in short", () => {
    assert.equal(summary([did("read", "Read a"), did("read", "Read a"), did("read", "Read b"), did("edit", "Edit a"), did("execute", "ls")]), "Read 2 files, edited 1, ran 1 command");
    assert.equal(summary([did("edit", "Edit a"), did("search", "x"), did("search", "y"), did(undefined, "z")]), "Edited 1 file, searched 2 times, did 1 other thing");
    assert.equal(summary([said("hm")]), "Said more");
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
