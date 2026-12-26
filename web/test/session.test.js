// The Session model, fed server updates by hand, with time ticked by hand (mock timers).
import {test} from "node:test";
import assert from "node:assert/strict";
import {Session, SLOW_MS} from "../src/session.js";

/** An output that keeps what it's given. */
function fakeOutput() {
    return {
        text: "",
        prompt: "",
        inline: false,
        apply(u) {
            if (u.type === "lines") this.text += (u.content ?? []).map((l) => `${l.map((sp) => sp.text).join("")}\n`).join("");
        },
        note(text) { this.text += `${text}\n`; },
        flush() {},
        setFullScreen() {},
        setInlinePrompt(on) { this.inline = on; },
        promptText() { return this.inline ? this.prompt : ""; },
    };
}

/**
 * A session sending to a list and telling a fake view, with time that
 * moves only when the test ticks it.
 * @param {import("node:test").TestContext} t
 */
function setup(t) {
    t.mock.timers.enable({apis: ["setTimeout", "Date"], now: 1000});
    const clock = t.mock.timers;
    const sent = [];
    const s = new Session((r) => sent.push(r), fakeOutput);
    /** What the session told. */
    const view = {changes: 0, pagers: [], answer: null, notes: []};
    s.on("change", () => view.changes++);
    s.on("pager", (p) => view.pagers.push(p));
    s.on("searched", (a) => { view.answer = a; });
    s.on("note", (text) => view.notes.push(text));
    return {s, clock, sent, view};
}

test("run sends the command; only one runs at a time", (t) => {
    const {s, sent} = setup(t);
    const c = s.run("sleep 1");
    assert.ok(c);
    assert.deepEqual(sent.at(-1), {type: "run", id: 1, command: "sleep 1"});
    assert.equal(s.running, c);
    assert.equal(s.run("ls"), null);
    assert.equal(s.run("   "), null);
    // While it runs, input goes to it.
    assert.ok(s.input("y\n"));
    assert.deepEqual(sent.at(-1), {type: "input", id: 1, data: "y\n"});
    s.apply({type: "exit", id: 1, code: 0, dir: "/tmp"});
    assert.equal(s.running, undefined);
    assert.equal(c.exitCode, 0);
    assert.equal(s.dir, "/tmp");
    assert.equal(s.input("y\n"), false);
});

test("a command shows as running only after SLOW_MS", (t) => {
    const {s, clock} = setup(t);
    const c = s.run("sleep 1");
    clock.tick(SLOW_MS - 1);
    assert.equal(c.slow, false);
    clock.tick(1);
    assert.equal(c.slow, true);
});

test("a quick command never shows as running", (t) => {
    const {s, clock} = setup(t);
    const c = s.run("true");
    clock.tick(10);
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    clock.tick(SLOW_MS);
    assert.equal(c.slow, false);
});

test("the shell's own output goes in a block between commands", (t) => {
    const {s} = setup(t);
    s.apply({type: "cell", id: 0, cell: 0, stream: "stdout"});
    s.apply({type: "lines", id: 0, cell: 0, from: 0, content: [[{text: "motd"}]]});
    s.apply({type: "lines", id: 0, cell: 0, from: 1, content: [[{text: "more"}]]});
    assert.equal(s.commands.length, 1);
    assert.equal(s.commands[0].output.text, "motd\nmore\n");
    assert.deepEqual(s.commandList, []);
    const c = s.run("ls");
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    // The rest of the cell before it, in its block.
    s.apply({type: "live", id: 0, cell: 0, content: [], cursor: [0, 0]});
    assert.equal(s.commands.length, 2);
    s.apply({type: "cell", id: 0, cell: 1, stream: "stderr"});
    assert.equal(s.commands.length, 3);
    assert.deepEqual(s.commandList, [c]);
});
