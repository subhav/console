// The Session model, fed server updates by hand, with time ticked by hand (mock timers).
import {test} from "node:test";
import assert from "node:assert/strict";
import {Session, SLOW_MS, paging} from "../src/session.js";

/** An output that keeps what it's given. */
function fakeOutput(isShell) {
    return {
        isShell,
        text: "",
        prompt: "",
        inline: false,
        fullScreen: false,
        flushed: 0,
        apply(u) {
            if (u.type === "lines") this.text += (u.content ?? []).map((l) => `${l.map((sp) => sp.text).join("")}\n`).join("");
        },
        note(text) { this.text += `${text}\n`; },
        flush() { this.flushed++; },
        setFullScreen(on) { this.fullScreen = on; },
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

test("hello asks for history; commands run since follow it", (t) => {
    const {s, sent} = setup(t);
    s.apply({type: "hello", shell: "bash 5", dir: "/home/me"});
    assert.deepEqual(sent, [{type: "history"}]);
    assert.equal(s.dir, "/home/me");
    s.run("ls");
    s.apply({type: "history", entries: ["old", "older"]});
    assert.deepEqual(s.history, ["old", "older", "ls"]);
});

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

test("waiting for a line: while the server says so", (t) => {
    const {s} = setup(t);
    const c = s.run("read -p 'Name: ' n");
    c.output.prompt = "Name: ";
    assert.equal(s.waiting, false);
    s.apply({type: "mode", id: c.id, echo: true, canonical: true, lineEditor: false, waiting: true});
    assert.equal(s.waiting, true);
    assert.equal(c.output.inline, true);
    assert.equal(s.prompting, true);
    assert.equal(s.secret, false);
    // What it writes meanwhile changes nothing.
    s.apply({type: "live", id: c.id, cell: 0, content: [[{text: "Name: "}]], cursor: [0, 6]});
    assert.equal(s.prompting, true);
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    assert.equal(s.waiting, false);
    assert.equal(c.output.inline, false);
});

test("no echo while waiting is a password", (t) => {
    const {s} = setup(t);
    s.run("read -s pw");
    s.apply({type: "mode", id: 1, echo: false, canonical: true, lineEditor: false, waiting: true});
    assert.equal(s.secret, true);
    assert.equal(s.prompting, true);
    // The mode is the command's: the next starts with echo on, and a late
    // update for the last is ignored.
    s.apply({type: "exit", id: 1, code: 0, dir: "/"});
    s.run("cat");
    s.apply({type: "mode", id: 1, echo: false, canonical: true, lineEditor: false, waiting: true});
    assert.deepEqual(s.mode, {echo: true, canonical: true, lineEditor: false, waiting: false});
});

test("a program reading keys is never waiting for a line", async (t) => {
    const {s} = setup(t);
    s.run("vi");
    s.apply({type: "mode", id: 1, echo: false, canonical: false, lineEditor: false, waiting: false});
    assert.equal(s.waiting, false);
    assert.equal(s.raw, true);
    // Its keys go to it, Tab too: nothing to complete here.
    s.connected = true;
    assert.equal(await s.complete("ab"), null);
});

test("a program reading a line in readline is given lines", (t) => {
    const {s, sent} = setup(t);
    s.run("python3");
    s.apply({type: "mode", id: 1, echo: false, canonical: false, lineEditor: true, waiting: true});
    assert.equal(s.raw, false);
    assert.equal(s.waiting, true);
    assert.equal(s.secret, false, "no echo, but not a password");
    // Readline completes.
    s.connected = true;
    const done = s.complete("ab");
    const {req} = sent.at(-1);
    assert.deepEqual(sent.at(-1), {type: "complete", req, command: "ab", id: 1});
    s.apply({type: "completions", req, word: "ab", items: [{value: "abc"}]});
    return done.then((r) => assert.deepEqual(r, {word: "ab", items: [{value: "abc"}]}));
});

test("a running program has its own history", (t) => {
    const {s, sent} = setup(t);
    s.history = ["ls"];
    const c = s.run("python3");
    assert.ok(c);
    assert.deepEqual(c.history, []);
    s.apply({type: "job", id: 1, pgid: 42, name: "python3"});
    assert.deepEqual(sent.at(-1), {type: "history", id: 1});
    // Typed before the answer comes: after it.
    assert.ok(s.line("1+1"));
    s.apply({type: "history", id: 1, entries: ["import os", "1+1"]});
    assert.deepEqual(c.history, ["import os", "1+1", "1+1"]);
    assert.deepEqual(s.history, ["ls", "python3"], "the shell's is apart");
    // Asked again once it's found in readline, not for every mode.
    const n = sent.length;
    s.apply({type: "mode", id: 1, echo: false, canonical: false, lineEditor: true, waiting: true});
    s.apply({type: "mode", id: 1, echo: true, canonical: true, lineEditor: false, waiting: false});
    s.apply({type: "mode", id: 1, echo: false, canonical: false, lineEditor: true, waiting: true});
    assert.equal(sent.length, n + 1);
    s.line("x = 1\nx");
    s.apply({type: "history", id: 1, entries: ["import os", "1+1"]});
    assert.deepEqual(c.history, ["import os", "1+1", "x = 1", "x"]);
});

test("completion while a command reads lines asks nothing", async (t) => {
    const {s, sent} = setup(t);
    s.connected = true;
    s.run("cat");
    const n = sent.length;
    assert.equal(await s.complete("x"), null);
    assert.equal(sent.length, n);
});

test("closed ends everything and answers waiting completions", async (t) => {
    const {s} = setup(t);
    s.connected = true;
    const done = s.complete("l");
    const c = s.run("sleep 9");
    assert.ok(c);
    s.apply({type: "closed", code: 1});
    assert.equal(await done, null);
    assert.deepEqual(s.state, {is: "exited", code: 1});
    assert.equal(s.running, undefined);
    assert.equal(s.run("ls"), null);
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

test("pager states, reading on, and the next command closing it", (t) => {
    const {s, sent, view} = setup(t);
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

test("pager search answers go to the view", (t) => {
    const {s, sent, view} = setup(t);
    const c = s.run("seq 1000000 | less");
    s.apply({type: "pager", id: c.id, state: "paused", lines: 72});
    s.pagerSearch(c, "99999");
    assert.deepEqual(sent.at(-1), {type: "pager", id: c.id, action: "search", query: "99999"});
    s.apply({type: "pager", id: c.id, state: "found", lines: 100000});
    assert.deepEqual(view.answer, {command: c, found: true});
    assert.equal(c.pager.state, "reading", "found isn't a state");
});

test("stop, interrupt, and errors", (t) => {
    const {s, sent, view} = setup(t);
    assert.equal(s.interrupt(), false);
    assert.equal(s.stop(), false);
    const c = s.run("yes");
    assert.ok(s.interrupt());
    assert.deepEqual(sent.at(-1), {type: "interrupt", id: c.id});
    assert.ok(s.stop());
    assert.equal(c.stopping, true);
    assert.deepEqual(sent.at(-1), {type: "stop", id: c.id});
    s.apply({type: "error", id: c.id, message: "boom"});
    assert.equal(c.exitCode, -1);
    assert.match(c.output.text, /console: boom/);
    s.apply({type: "hello", shell: "bash", dir: "/"});
    s.apply({type: "error", message: "can't open"});
    assert.deepEqual(view.notes, ["can't open"]);
});

test("size is sent once connected, and only when it changes", (t) => {
    const {s, sent} = setup(t);
    s.resize(80, 24);
    assert.deepEqual(sent, []);
    s.setConnected(true);
    assert.deepEqual(sent, [{type: "resize", cols: 80, rows: 24}]);
    s.resize(80, 24);
    s.resize(100, 24);
    assert.deepEqual(sent.at(-1), {type: "resize", cols: 100, rows: 24});
    assert.equal(sent.length, 2);
});

test("a job is shown only while its command runs", (t) => {
    const {s} = setup(t);
    const c = s.run("make");
    s.apply({type: "job", id: c.id, pgid: 42, name: "cc"});
    assert.deepEqual(c.job, {pgid: 42, name: "cc"});
    s.apply({type: "exit", id: c.id, code: 0, dir: "/"});
    s.apply({type: "job", id: c.id, pgid: 43});
    assert.equal(c.job, null);
});

test("a lost connection loses its shell, and ends the session", (t) => {
    const {s} = setup(t);
    s.setConnected(true);
    s.apply({type: "hello", shell: "bash", dir: "/home/me"});
    s.apply({type: "history", entries: ["old"]});
    const asked = s.complete("ab"); // waiting on the shell
    const c = s.run("sleep 100");
    assert.ok(c);
    s.setConnected(false);
    assert.equal(c.done, true);
    assert.equal(c.exitCode, -1);
    assert.equal(s.state.is, "lost");
    assert.match(s.why, /connection was lost/);
    assert.equal(s.ended, true);
    assert.equal(s.run("echo more"), null, "nothing more runs");
    return asked.then((r) => assert.equal(r, null));
});

test("a lost connection waits to attach again, and then the session is as the server says", (t) => {
    const {s, sent} = setup(t);
    s.setConnected(true);
    s.apply({type: "hello", shell: "bash", dir: "/home/me", session: "abc"});
    const c = s.run("sleep 100");
    s.setConnected(false);
    assert.equal(s.state.is, "away");
    assert.equal(s.ended, false);
    assert.equal(c.done, false, "still running, for all the client knows");
    assert.equal(s.run("echo more"), null, "nothing runs while away");

    s.setConnected(true);
    s.apply({type: "hello", shell: "bash", dir: "/tmp", session: "abc", attached: true});
    s.apply({type: "command", id: 1, command: "sleep 100", dir: "/home/me", started: 500, ended: 900, code: 0});
    s.apply({type: "command", id: 2, command: "cat", dir: "/tmp", started: 950});
    s.apply({type: "cell", id: 2, cell: 0, stream: "stdout"});
    s.apply({type: "lines", id: 2, cell: 0, from: 0, content: [[{text: "meow"}]]});
    assert.equal(s.ready, true);
    assert.deepEqual(s.commands.map((c) => [c.id, c.input, c.done, c.exitCode]), [[1, "sleep 100", true, 0], [2, "cat", false, undefined]]);
    assert.equal(s.commands[0].endedAt - s.commands[0].startedAt, 400);
    assert.equal(s.running?.output.text, "meow\n");
    assert.equal(s.dir, "/tmp");
    s.apply({type: "exit", id: 2, code: 0, dir: "/tmp"});
    s.run("ls");
    assert.equal(sent.at(-1).id, 3, "new commands follow those remembered");
});

test("a session gone ends", (t) => {
    const {s} = setup(t);
    s.setConnected(true);
    s.apply({type: "hello", shell: "bash", dir: "/", session: "abc"});
    const c = s.run("sleep 100");
    s.apply({type: "gone", message: "The session was opened in another window."});
    assert.equal(s.ended, true);
    assert.equal(c.done, true);
    assert.equal(c.output.text, "", "why is said once, for the session: the command itself goes on");
    assert.equal(s.why, "The session was opened in another window.");
    assert.equal(s.id, "");
});

test("a session left on purpose is lost, but known, to attach to again", (t) => {
    const {s, sent} = setup(t);
    s.setConnected(true);
    s.detach();
    assert.equal(sent.length, 0, "there's none to leave yet");
    s.apply({type: "hello", shell: "bash", dir: "/", session: "abc"});
    s.detach();
    assert.deepEqual(sent.at(-1), {type: "detach"});
    s.apply({type: "gone", message: "Detached"});
    assert.deepEqual(s.state, {is: "lost", why: "Detached", detached: "abc"});
});

test("an error before hello says why there's no shell, until there is", (t) => {
    const {s} = setup(t);
    s.apply({type: "error", message: "fish hasn't started after 10s"});
    assert.equal(s.why, "Connecting…\nfish hasn't started after 10s");
    s.apply({type: "hello", shell: "fish", dir: "/"});
    assert.equal(s.why, "");
});

test("lines are asked for, and answered", async (t) => {
    const {s, sent} = setup(t);
    s.setConnected(true);
    const got = s.lines(3, 1, 10, 12);
    const {req} = sent.at(-1);
    assert.deepEqual(sent.at(-1), {type: "lines", req, id: 3, cell: 1, from: 10, to: 12});
    s.apply({type: "range", req, content: [[{text: "a"}], []]});
    assert.deepEqual(await got, [[{text: "a"}], []]);
    const gone = s.lines(1, 0, 0, 1);
    s.apply({type: "range", req: req + 1, message: "no longer kept"});
    assert.equal(await gone, "no longer kept");
    const lost = s.lines(2, 0, 0, 1);
    s.setConnected(false);
    assert.equal(await lost, "The connection was lost.");
});

test("another window's command is as one's own", (t) => {
    const {s, clock} = setup(t);
    s.apply({type: "command", id: 1, command: "make", dir: "/src", started: 5, new: true});
    assert.equal(s.running?.input, "make");
    assert.equal(s.running.slow, false);
    clock.tick(SLOW_MS);
    assert.equal(s.running.slow, true);
    assert.deepEqual(s.history, ["make"]);
    // The history it asks for says nothing new to this one, which didn't.
    s.apply({type: "history", entries: ["make"]});
    assert.deepEqual(s.history, ["make"]);
    // Lines it left unread go back to whoever typed them.
    const unread = [];
    s.on("unread", (text) => unread.push(text));
    s.apply({type: "terminal", cols: 80, rows: 24, active: false});
    s.apply({type: "exit", id: 1, code: 0, dir: "/src", unread: "ls\n"});
    assert.deepEqual(unread, []);
    assert.equal(s.run("true")?.id, 2);
});
