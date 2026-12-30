import {beforeEach, test} from "node:test";
import assert from "node:assert/strict";
import {Agent} from "../src/agent.js";

/** The agents' ends of their connections, the last of them last. @type {FakeSocket[]} */
let sockets = [];
class FakeSocket {
    static OPEN = 1;
    readyState = 1;
    onmessage = (/** @type {{data: string}} */ e) => {};
    onclose = () => {};
    /** @type {any[]} */
    sent = [];
    constructor() {
        sockets.push(this);
    }
    /** @param {string} data */
    send(data) {
        this.sent.push(JSON.parse(data));
    }
    close() {}
    /** @param {object} message */
    says(message) {
        this.onmessage({data: JSON.stringify(message)});
    }
    /** Answers the last it was asked by a method, and has that heeded. @param {string} method @param {object} result */
    async answers(method, result) {
        const {id} = this.sent.findLast((m) => m.method === method);
        this.says({jsonrpc: "2.0", id, result});
        await settled();
    }
    /** Refuses it instead, as the conversation is open elsewhere. @param {string} method */
    async refuses(method) {
        const {id} = this.sent.findLast((m) => m.method === method);
        this.says({jsonrpc: "2.0", id, error: {code: -32600, message: "in use", data: {reason: "thread_active_writer", details: "in use"}}});
        await settled();
    }
    async greets() {
        this.says({type: "host", home: "/home/me"});
        this.says({type: "agent", dir: "/src"});
        await this.answers("initialize", {protocolVersion: 1, agentInfo: {title: "Fake Agent"}, agentCapabilities: {loadSession: true, sessionCapabilities: {list: {}}}});
    }
    /** @param {string} sessionId @param {object} update */
    updates(sessionId, update) {
        this.says({jsonrpc: "2.0", method: "session/update", params: {sessionId, update}});
    }
}
const settled = () => new Promise((resolve) => setImmediate(resolve));
const says = (/** @type {string} */ text, kind = "agent") => ({sessionUpdate: `${kind}_message_chunk`, content: {type: "text", text}});

/** @type {Agent} */
let agent;
beforeEach(() => {
    sockets = [];
    // @ts-ignore
    globalThis.WebSocket = FakeSocket;
    agent = new Agent(() => /** @type {any} */ (new FakeSocket()), "/src");
    agent.connect();
});

test("one opened before a new one has begun is the one shown", async () => {
    const [s] = sockets;
    await s.greets();
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", title: "Old"}]});
    agent.open(agent.recent[0]);
    await s.answers("session/new", {sessionId: "new"});
    s.updates("old", says("why?", "user"));
    s.updates("old", says("because"));
    assert.equal(agent.state, "starting");
    await s.answers("session/load", {});
    assert.deepEqual([agent.state, agent.sessionId, agent.turns.length, agent.turns[0].text], ["ready", "old", 1, "why?"]);
});

/** The conversation "old", opened. @param {FakeSocket} s @param {string} updatedAt when it last changed */
async function opened(s, updatedAt) {
    await s.greets();
    agent.open({sessionId: "old", cwd: "/src"});
    await s.answers("session/load", {modes: {currentModeId: "ask", availableModes: [{id: "ask", name: "Ask"}, {id: "auto", name: "Auto"}]}});
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt}]});
}

test("a conversation from before is gone on with", async () => {
    const [s] = sockets;
    await opened(s, "9:00");
    agent.ask("and then?");
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt: "9:00"}]});
    assert.deepEqual(s.sent.at(-1).params, {sessionId: "old", prompt: [{type: "text", text: "and then?"}]});
    assert.equal(sockets.length, 1);
});

test("if another program has gone on with it, it's read again before it's asked", async () => {
    const [s] = sockets;
    await opened(s, "9:00");
    agent.set("", "auto");
    await s.answers("session/set_mode", {});
    agent.ask("and then?");
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt: "9:05"}]});
    assert.equal(sockets.length, 2);
    const again = sockets[1];
    await again.greets();
    again.updates("old", says("from a terminal", "user"));
    assert.ok(!again.sent.some((m) => m.method === "session/prompt"));
    await again.answers("session/load", {modes: {currentModeId: "ask", availableModes: [{id: "ask", name: "Ask"}, {id: "auto", name: "Auto"}]}});
    assert.equal(again.sent.find((m) => m.method === "session/set_mode").params.modeId, "auto", "as it was");
    assert.deepEqual(agent.turns.map((t) => t.text), ["from a terminal", "and then?"]);
    assert.equal(again.sent.at(-1).method, "session/prompt");
});

test("one another program has open isn't gone on with, and what was asked still can be", async () => {
    const [s] = sockets;
    await opened(s, "9:00");
    agent.ask("and then?");
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt: "9:00"}]});
    await s.refuses("session/prompt");
    assert.equal(agent.state, "ended");
    assert.match(agent.problem, /^Another program has this conversation open/);
    assert.equal(agent.turns.length, 0);
    agent.connect();
    await sockets[1].greets();
    await sockets[1].refuses("session/load");
    assert.match(agent.problem, /^Another program/);
    agent.connect();
    await sockets[2].greets();
    await sockets[2].answers("session/load", {});
    assert.equal(sockets[2].sent.at(-1).params.prompt[0].text, "and then?");
});

test("another folder, before it has begun, starts it again there", async () => {
    await sockets[0].greets();
    agent.goTo("/tmp");
    await settled();
    assert.equal(agent.state, "starting");
    assert.equal(agent.problem, "");
    assert.equal(sockets.length, 2);
    sockets[0].onclose();
    assert.equal(agent.state, "starting");
});

test("what's asked as it starts is asked once it can be; and when it has ended, it starts again", async () => {
    const [s] = sockets;
    agent.ask("first");
    await s.greets();
    await s.answers("session/new", {sessionId: "new"});
    assert.deepEqual(s.sent.at(-1).params.prompt, [{type: "text", text: "first"}]);
    s.onclose();
    await settled();
    assert.equal(agent.state, "ended");
    agent.ask("again");
    await sockets[1].greets();
    assert.equal(sockets[1].sent.at(-1).params.sessionId, "new");
    await sockets[1].answers("session/load", {});
    assert.deepEqual(sockets[1].sent.at(-1).params.prompt, [{type: "text", text: "again"}]);
});

test("what it's asked elsewhere, as by Remote Control, is shown, and what that needs allowed can be", async () => {
    const [s] = sockets;
    await opened(s, "9:00");
    s.updates("old", says("and from a phone?", "user"));
    s.updates("old", says("Let me see."));
    s.updates("old", {sessionUpdate: "tool_call", toolCallId: "t1", title: "Edit", kind: "edit", status: "pending"});
    const ask = (/** @type {string} */ id) => s.says({jsonrpc: "2.0", id, method: "session/request_permission",
        params: {sessionId: "old", toolCall: {toolCallId: "t1"}, options: [{optionId: "yes", name: "Allow", kind: "allow_once"}]}});
    ask("p7");
    assert.deepEqual(agent.turns.map((t) => t.text).slice(-1), ["and from a phone?"]);
    assert.ok(!s.sent.some((m) => m.id === "p7"), "it waits for an answer");
    agent.asks?.answer?.("yes");
    assert.deepEqual(s.sent.at(-1).result, {outcome: {outcome: "selected", optionId: "yes"}});

    // Answered there instead.
    ask("p8");
    s.says({jsonrpc: "2.0", method: "$/cancel_request", params: {requestId: "p8"}});
    assert.equal(agent.asks, undefined);

    // Told something else, in place of an answer: in the same agent, though the conversation has changed.
    ask("p9");
    agent.ask("no, stop");
    await settled();
    assert.ok(s.sent.some((m) => m.method === "session/cancel"));
    assert.deepEqual(s.sent.find((m) => m.id === "p9").result, {outcome: {outcome: "cancelled"}});
    assert.equal(s.sent.at(-1).method, "session/prompt");
    assert.equal(sockets.length, 1);
    assert.ok(agent.turns.at(-2)?.over);
});

test("a question from elsewhere as it answers ours is shown, and ours goes on", async () => {
    const [s] = sockets;
    await opened(s, "9:00");
    agent.ask("ours");
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt: "9:00"}]});
    s.updates("old", says("ours", "user")); // as some say again
    s.updates("old", says("On it."));
    s.updates("old", {...says("theirs", "user"), messageId: "x"});
    s.updates("old", says("That too."));
    assert.deepEqual(agent.turns.map((t) => [t.text, t.over]), [["ours", false], ["theirs", false]]);
    assert.equal(agent.state, "working");
    await s.answers("session/prompt", {stopReason: "end_turn"});
    assert.deepEqual(agent.turns.map((t) => [t.over, t.parts.length]), [[true, 1], [false, 1]]);
    assert.equal(agent.state, "ready");
});

test("what there is to choose is as it says, and what the user chose is so again", async () => {
    const [s] = sockets;
    const options = (/** @type {string} */ model, /** @type {string} */ mode) => ({configOptions: [
        {id: "model", name: "Model", category: "model", type: "select", currentValue: model, options: [{group: "g", name: "All", options: [{value: "a", name: "A"}, {value: "b", name: "B"}]}]},
        {id: "x", name: "X", type: "boolean", currentValue: true},
        {id: "mode", name: "Mode", category: "mode", type: "select", currentValue: mode, options: [{value: "ask", name: "Ask"}, {value: "auto", name: "Auto"}]},
    ]});
    await s.greets();
    await s.answers("session/new", {sessionId: "new", ...options("a", "ask"), modes: {currentModeId: "ask", availableModes: []}});
    const values = () => agent.settings.map((s) => s.value).join(" ");
    assert.equal(values(), "a ask");
    agent.set("model", "b");
    assert.deepEqual(s.sent.at(-1).params, {sessionId: "new", configId: "model", value: "b"});
    await s.answers("session/set_config_option", options("b", "ask"));
    agent.set("mode", "auto");
    await s.answers("session/set_config_option", options("b", "auto"));
    s.updates("new", {sessionUpdate: "current_mode_update", currentModeId: "ask"}); // by itself
    assert.equal(values(), "b ask");

    agent.id = "new";
    agent.end();
    agent.connect();
    await sockets[1].greets();
    await sockets[1].answers("session/load", options("a", "ask"));
    assert.deepEqual(sockets[1].sent.filter((m) => m.method === "session/set_config_option").map((m) => m.params.value), ["b"]);
});
