// The Session model, fed server updates by hand, with a clock run by hand.
import {test} from "node:test";
import assert from "node:assert/strict";
import {Session, QUIET_MS, SLOW_MS, paging} from "../src/session.js";

/** A clock whose time moves only when told to. */
class FakeClock {
    t = 1000;
    next = 1;
    /** @type {Map<number, {at: number, f: () => void}>} */
    timers = new Map();
    now = () => this.t;
    setTimeout = (f, ms) => {
        const id = this.next++;
        this.timers.set(id, {at: this.t + ms, f});
        return id;
    };
    clearTimeout = (id) => this.timers.delete(id);
    /** Moves time on, firing what falls due, in order. */
    tick(ms) {
        const end = this.t + ms;
        for (;;) {
            const due = [...this.timers].filter(([, x]) => x.at <= end).sort((a, b) => a[1].at - b[1].at)[0];
            if (!due) break;
            this.timers.delete(due[0]);
            this.t = due[1].at;
            due[1].f();
        }
        this.t = end;
    }
}

/** An output that keeps what it's given. */
function fakeOutput(isShell) {
    return {
        isShell,
        text: "",
        prompt: "",
        inline: false,
        fullScreen: false,
        flushed: 0,
        append(stream, data) { this.text += data; },
        flush() { this.flushed++; },
        setFullScreen(on) { this.fullScreen = on; },
        setInlinePrompt(on) { this.inline = on; },
        promptText() { return this.inline ? this.prompt : ""; },
    };
}

function setup() {
    const clock = new FakeClock();
    const sent = [];
    const view = {
        changes: 0,
        /** @type {any[]} */
        pagers: [],
        /** @type {any} */
        answer: null,
        notes: [],
        newOutput: fakeOutput,
        changed() { this.changes++; },
        pagerChanged(command, from) { this.pagers.push({command, from}); },
        searched(command, found) { this.answer = {command, found}; },
        note(text) { this.notes.push(text); },
    };
    const s = new Session((r) => sent.push(r), view, clock);
    return {s, clock, sent, view};
}

test("hello asks for history; commands run since follow it", () => {
    const {s, sent} = setup();
    s.apply({type: "hello", shell: "bash 5", dir: "/home/me"});
    assert.deepEqual(sent, [{type: "history"}]);
    assert.equal(s.dir, "/home/me");
    s.run("ls");
    s.apply({type: "history", entries: ["old", "older"]});
    assert.deepEqual(s.history, ["old", "older", "ls"]);
});

test("run sends the command; only one runs at a time", () => {
    const {s, sent} = setup();
    const c = s.run("sleep 1");
    assert.ok(c);
    assert.deepEqual(sent.at(-1), {type: "run", id: 1, command: "sleep 1"});
    assert.equal(s.running, c);
    assert.equal(s.run("ls"), null);
    assert.equal(s.run("   "), null);
    // While it runs, input goes to it.
    assert.ok(s.input("y\n"));
    assert.deepEqual(sent.at(-1), {type: "input", data: "y\n"});
    s.apply({type: "exit", id: 1, code: 0, dir: "/tmp"});
    assert.equal(s.running, undefined);
    assert.equal(c.exitCode, 0);
    assert.equal(s.dir, "/tmp");
    assert.equal(s.input("y\n"), false);
});

test("a command shows as running only after SLOW_MS", () => {
    const {s, clock} = setup();
    const c = s.run("sleep 1");
    clock.tick(SLOW_MS - 1);
    assert.equal(c.slow, false);
    clock.tick(1);
    assert.equal(c.slow, true);
});

test("a quick command never shows as running", () => {
    const {s, clock} = setup();
    const c = s.run("true");
    clock.tick(10);
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    clock.tick(SLOW_MS);
    assert.equal(c.slow, false);
});

test("waiting for a line: once output and mode are still for QUIET_MS", () => {
    const {s, clock} = setup();
    const c = s.run("read -p 'Name: ' n");
    s.apply({type: "output", id: c.id, stream: "stdout", data: "Name: "});
    c.output.prompt = "Name: ";
    clock.tick(QUIET_MS - 1);
    assert.equal(s.waiting, false);
    s.apply({type: "output", id: c.id, stream: "stdout", data: ""}); // stirs again
    clock.tick(QUIET_MS - 1);
    assert.equal(s.waiting, false);
    clock.tick(1);
    assert.equal(s.waiting, true);
    assert.equal(c.output.inline, true);
    assert.equal(s.prompting, true);
    assert.equal(s.secret, false);
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    assert.equal(s.waiting, false);
    assert.equal(c.output.inline, false);
});

test("no echo while waiting is a password", () => {
    const {s, clock} = setup();
    s.run("read -s pw");
    s.apply({type: "mode", echo: false, canonical: true});
    clock.tick(QUIET_MS);
    assert.equal(s.secret, true);
    assert.equal(s.prompting, true);
});

test("a program reading keys is never waiting for a line", () => {
    const {s, clock, sent} = setup();
    s.run("vi");
    s.apply({type: "mode", echo: false, canonical: false});
    clock.tick(10 * QUIET_MS);
    assert.equal(s.waiting, false);
    // But it can be asked for completions.
    s.connected = true;
    const done = s.complete("ab");
    assert.deepEqual(sent.at(-1), {type: "complete", id: 1, command: "ab"});
    s.apply({type: "completions", id: 1, word: "ab", items: [{value: "abc"}]});
    return done.then((r) => assert.deepEqual(r, {word: "ab", items: [{value: "abc"}]}));
});

test("completion while a command reads lines asks nothing", async () => {
    const {s, sent} = setup();
    s.connected = true;
    s.run("cat");
    const n = sent.length;
    assert.equal(await s.complete("x"), null);
    assert.equal(sent.length, n);
});

test("closed ends everything and answers waiting completions", async () => {
    const {s} = setup();
    s.connected = true;
    const done = s.complete("l");
    const c = s.run("sleep 9");
    assert.ok(c);
    s.apply({type: "closed", code: 1});
    assert.deepEqual(await done, {word: "", items: []});
    assert.equal(s.closed, 1);
    assert.equal(s.running, undefined);
    assert.equal(s.run("ls"), null);
});

test("the shell's own output goes in a block between commands", () => {
    const {s} = setup();
    s.apply({type: "output", id: 0, stream: "stdout", data: "motd\n"});
    s.apply({type: "output", id: 0, stream: "stdout", data: "more\n"});
    assert.equal(s.commands.length, 1);
    assert.equal(s.commands[0].output.text, "motd\nmore\n");
    assert.deepEqual(s.commandList, []);
    const c = s.run("ls");
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    s.apply({type: "output", id: 0, stream: "stderr", data: "bg job done\n"});
    assert.equal(s.commands.length, 3);
    assert.deepEqual(s.commandList, [c]);
});

test("pager states, reading on, and the next command closing it", () => {
    const {s, sent, view} = setup();
    const events = view.pagers;
    const c = s.run("git log");
    s.apply({type: "pager", id: c.id, state: "open", lines: 0});
    s.apply({type: "pager", id: c.id, state: "paused", lines: 72});
    assert.deepEqual(events.map((e) => e.from), [null, "open"]);
    assert.ok(paging(c));
    s.pagerMore(c, 72);
    assert.equal(c.pager.state, "reading");
    assert.deepEqual(sent.at(-1), {type: "pager", id: c.id, action: "more", lines: 72});
    s.pagerMore(c, 72); // already reading: nothing more asked
    assert.equal(sent.filter((r) => r.action === "more").length, 1);
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    assert.ok(paging(c), "a finished command's pager can still be read");
    s.run("ls");
    assert.equal(c.pager.state, "closed");
});

test("pager search answers go to the view", () => {
    const {s, sent, view} = setup();
    const c = s.run("seq 1000000 | less");
    s.apply({type: "pager", id: c.id, state: "paused", lines: 72});
    s.pagerSearch(c, "99999");
    assert.deepEqual(sent.at(-1), {type: "pager", id: c.id, action: "search", query: "99999"});
    s.apply({type: "pager", id: c.id, state: "found", lines: 100000});
    assert.deepEqual(view.answer, {command: c, found: true});
    assert.equal(c.pager.state, "reading", "found isn't a state");
});

test("stop, interrupt, and errors", () => {
    const {s, sent, view} = setup();
    assert.equal(s.interrupt(), false);
    assert.equal(s.stop(), false);
    const c = s.run("yes");
    assert.ok(s.interrupt());
    assert.deepEqual(sent.at(-1), {type: "interrupt"});
    assert.ok(s.stop());
    assert.equal(c.stopping, true);
    assert.deepEqual(sent.at(-1), {type: "stop"});
    s.apply({type: "error", id: c.id, message: "boom"});
    assert.equal(c.exitCode, -1);
    assert.match(c.output.text, /console: boom/);
    s.apply({type: "error", message: "can't open"});
    assert.deepEqual(view.notes, ["can't open"]);
});

test("size is sent once connected, and only when it changes", () => {
    const {s, sent} = setup();
    s.resize(80, 24);
    assert.deepEqual(sent, []);
    s.setConnected(true);
    assert.deepEqual(sent, [{type: "resize", cols: 80, rows: 24}]);
    s.resize(80, 24);
    s.resize(100, 24);
    assert.deepEqual(sent.at(-1), {type: "resize", cols: 100, rows: 24});
    assert.equal(sent.length, 2);
});

test("a job is shown only while its command runs", () => {
    const {s} = setup();
    const c = s.run("make");
    s.apply({type: "job", id: c.id, pgid: 42, name: "cc"});
    assert.deepEqual(c.job, {pgid: 42, name: "cc"});
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    s.apply({type: "job", id: c.id, pgid: 43});
    assert.equal(c.job, null);
});
