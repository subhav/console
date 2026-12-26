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
    async greets() {
        this.says({type: "agent", dir: "/src", home: "/home/me"});
        await this.answers("initialize", {protocolVersion: 1, agentInfo: {title: "Fake Agent"}, agentCapabilities: {loadSession: true, sessionCapabilities: {list: {}, fork: {}}}});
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
    agent = new Agent(() => new URL("ws://here"), "/src");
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

test("a conversation from before is copied once it's gone on with, and not till then", async () => {
    const [s] = sockets;
    await s.greets();
    agent.open({sessionId: "old", cwd: "/src"});
    await s.answers("session/load", {});
    assert.ok(!s.sent.some((m) => m.method === "session/fork"));
    assert.equal(agent.id, "", "it isn't ours");
    agent.ask("and then?");
    await s.answers("session/fork", {sessionId: "copy"});
    assert.equal(s.sent.at(-1).method, "session/prompt");
    assert.deepEqual([s.sent.at(-1).params.sessionId, agent.id], ["copy", "copy"]);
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
