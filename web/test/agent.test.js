import {beforeEach, test} from "node:test";
import assert from "node:assert/strict";
import {Agent} from "../src/agent/agent.js";

/** The agents' sessions, as their connections have them, the last of them last. @type {FakeSession[]} */
let sessions = [];
/** A session, for one client: what that says, it's told of. */
class FakeSession extends EventTarget {
    /** What was said, as all are told. @type {any[]} */
    log = [];
    /** What the client said to the agent. @type {any[]} */
    sent = [];
    /** What it said to the session itself. @type {string[]} */
    told = [];
    /** Whether what's said gets there. */
    up = true;
    id = `session${sessions.length}`;
    constructor() {
        super();
        sessions.push(this);
    }
    connect() {}
    leave() {
        this.told.push("bye");
    }
    /** @param {any} message */
    send(message) {
        if (!this.up) return;
        if (message.type) return this.told.push(message.type);
        this.sent.push(message);
        if (!String(message.id).startsWith("~")) this.said("client", message);
    }
    /** @param {object} detail */
    tells(detail) {
        this.dispatchEvent(new CustomEvent("update", {detail}));
    }
    /** @param {string} from @param {any} message */
    said(from, message) {
        const aside = String(message.id).startsWith("~");
        const said = {type: "said", from, at: Date.now(), message, ...aside ? {} : {n: this.log.length + 1}};
        if (!aside) this.log.push(said);
        if (this.up) this.tells(said);
    }
    /** @param {object} message of the agent's */
    says(message) {
        this.said("agent", {jsonrpc: "2.0", ...message});
    }
    /** Has the client be told of all there has been, as it comes. */
    async joins() {
        this.up = true;
        this.tells({type: "host", home: "/home/me"});
        this.tells({type: "agent", session: this.id, dir: "/src", now: Date.now()});
        for (const said of this.log) this.tells(said);
        this.tells({type: "live"});
        await settled();
    }
    async lost() {
        this.up = false;
        this.dispatchEvent(new Event("close"));
        await settled();
    }
    /** Answers the last it was asked by a method, and has that heeded. @param {string} method @param {object} result */
    async answers(method, result) {
        const {id} = this.sent.findLast((m) => m.method === method);
        this.says({id, result});
        await settled();
    }
    /** Refuses it instead, as the conversation is open elsewhere. @param {string} method */
    async refuses(method) {
        const {id} = this.sent.findLast((m) => m.method === method);
        this.says({id, error: {code: -32600, message: "in use", data: {reason: "thread_active_writer", details: "in use"}}});
        await settled();
    }
    async greets() {
        await this.joins();
        await this.answers("initialize", {protocolVersion: 1, agentInfo: {title: "Fake Agent"}, agentCapabilities: {loadSession: true, sessionCapabilities: {list: {}}}});
    }
    /** @param {string} sessionId @param {object} update */
    updates(sessionId, update) {
        this.says({method: "session/update", params: {sessionId, update}});
    }
    /** The last it was asked, but for itself alone. */
    get last() {
        return this.sent.findLast((m) => !String(m.id).startsWith("~"));
    }
}
const settled = () => new Promise((resolve) => setImmediate(resolve));
const says = (/** @type {string} */ text, kind = "agent") => ({sessionUpdate: `${kind}_message_chunk`, content: {type: "text", text}});

/** A client, at a session there is, or one of its own. @param {string} [id] @param {string} [session] */
const joined = (id, session) => new Agent(() => /** @type {any} */ (new FakeSession()), "/src", id, session);

/** @type {Agent} */
let agent;
beforeEach(() => {
    sessions = [];
    agent = joined();
    agent.connect();
});

test("one opened before a new one has begun is the one shown", async () => {
    const [s] = sessions;
    await s.greets();
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", title: "Old"}]});
    agent.open(agent.recent[0]);
    await s.answers("session/new", {sessionId: "new"});
    s.updates("old", says("why?", "user"));
    s.updates("old", says("because"));
    assert.equal(agent.state, "starting");
    await s.answers("session/load", {});
    assert.deepEqual([agent.state, agent.sessionId, agent.conversation.turns.length, agent.conversation.turns[0].text], ["ready", "old", 1, "why?"]);
});

/** The conversation "old", opened. @param {FakeSession} s @param {string} updatedAt when it last changed */
async function opened(s, updatedAt) {
    await s.greets();
    agent.open({sessionId: "old", cwd: "/src"});
    await s.answers("session/load", {modes: {currentModeId: "ask", availableModes: [{id: "ask", name: "Ask"}, {id: "auto", name: "Auto"}]}});
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt}]});
}

test("a conversation from before is gone on with", async () => {
    const [s] = sessions;
    await opened(s, "9:00");
    agent.ask("and then?");
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt: "9:00"}]});
    assert.deepEqual(s.last.params, {sessionId: "old", prompt: [{type: "text", text: "and then?"}]});
    assert.equal(sessions.length, 1);
});

test("if another program has gone on with it, it's read again before it's asked", async () => {
    const [s] = sessions;
    await opened(s, "9:00");
    agent.set("", "auto");
    await s.answers("session/set_mode", {});
    agent.ask("and then?");
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt: "9:05"}]});
    assert.equal(sessions.length, 2);
    const again = sessions[1];
    await again.greets();
    again.updates("old", says("from a terminal", "user"));
    assert.ok(!again.sent.some((m) => m.method === "session/prompt"));
    await again.answers("session/load", {modes: {currentModeId: "ask", availableModes: [{id: "ask", name: "Ask"}, {id: "auto", name: "Auto"}]}});
    assert.equal(again.sent.find((m) => m.method === "session/set_mode").params.modeId, "auto", "as it was");
    assert.deepEqual(agent.conversation.turns.map((t) => t.text), ["from a terminal", "and then?"]);
    assert.equal(again.last.method, "session/prompt");
});

test("one another program has open isn't gone on with, and what was asked still can be", async () => {
    const [s] = sessions;
    await opened(s, "9:00");
    agent.ask("and then?");
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt: "9:00"}]});
    await s.refuses("session/prompt");
    assert.equal(agent.state, "ended");
    assert.match(agent.problem, /^Another program has this conversation open/);
    assert.equal(agent.conversation.turns.length, 0);
    agent.connect();
    await sessions[1].greets();
    await sessions[1].refuses("session/load");
    assert.match(agent.problem, /^Another program/);
    agent.connect();
    await sessions[2].greets();
    await sessions[2].answers("session/load", {});
    assert.equal(sessions[2].last.params.prompt[0].text, "and then?");
});

test("another folder, before it has begun, starts it again there", async () => {
    await sessions[0].greets();
    agent.goTo("/tmp");
    await settled();
    assert.equal(agent.state, "starting");
    assert.equal(agent.problem, "");
    assert.equal(sessions.length, 2);
    sessions[0].tells({type: "gone"});
    assert.equal(agent.state, "starting");
});

test("what's asked as it starts is asked once it can be; and when it has ended, it starts again", async () => {
    const [s] = sessions;
    agent.ask("first");
    await s.greets();
    await s.answers("session/new", {sessionId: "new"});
    assert.deepEqual(s.last.params.prompt, [{type: "text", text: "first"}]);
    s.tells({type: "gone"});
    await settled();
    assert.equal(agent.state, "ended");
    agent.ask("again");
    await sessions[1].greets();
    assert.equal(sessions[1].last.params.sessionId, "new");
    await sessions[1].answers("session/load", {});
    assert.deepEqual(sessions[1].last.params.prompt, [{type: "text", text: "again"}]);
});

test("what it's asked elsewhere, as by Remote Control, is shown, and what that needs allowed can be", async () => {
    const [s] = sessions;
    await opened(s, "9:00");
    s.updates("old", says("and from a phone?", "user"));
    s.updates("old", says("Let me see."));
    s.updates("old", {sessionUpdate: "tool_call", toolCallId: "t1", title: "Edit", kind: "edit", status: "pending"});
    const ask = (/** @type {string} */ id) => s.says({id, method: "session/request_permission",
        params: {sessionId: "old", toolCall: {toolCallId: "t1"}, options: [{optionId: "yes", name: "Allow", kind: "allow_once"}]}});
    ask("p7");
    assert.deepEqual(agent.conversation.turns.map((t) => t.text).slice(-1), ["and from a phone?"]);
    assert.ok(!s.sent.some((m) => m.id === "p7"), "it waits for an answer");
    agent.conversation.asks?.answer?.("yes");
    assert.deepEqual(s.last.result, {outcome: {outcome: "selected", optionId: "yes"}});

    // Answered there instead.
    ask("p8");
    s.says({method: "$/cancel_request", params: {requestId: "p8"}});
    assert.equal(agent.conversation.asks, undefined);

    // Told something else, in place of an answer: in the same agent, though the conversation has changed.
    ask("p9");
    agent.ask("no, stop");
    await settled();
    assert.ok(s.sent.some((m) => m.method === "session/cancel"));
    assert.deepEqual(s.sent.find((m) => m.id === "p9").result, {outcome: {outcome: "cancelled"}});
    assert.equal(s.last.method, "session/prompt");
    assert.equal(sessions.length, 1);
    assert.ok(agent.conversation.turns.at(-2)?.over);
});

test("a question from elsewhere as it answers ours is shown, and ours goes on", async () => {
    const [s] = sessions;
    await opened(s, "9:00");
    agent.ask("ours");
    await s.answers("session/list", {sessions: [{sessionId: "old", cwd: "/src", updatedAt: "9:00"}]});
    s.updates("old", says("ours", "user")); // as some say again
    s.updates("old", says("On it."));
    s.updates("old", {...says("theirs", "user"), messageId: "x"});
    s.updates("old", says("That too."));
    assert.deepEqual(agent.conversation.turns.map((t) => [t.text, t.over]), [["ours", false], ["theirs", false]]);
    assert.equal(agent.state, "working");
    await s.answers("session/prompt", {stopReason: "end_turn"});
    assert.deepEqual(agent.conversation.turns.map((t) => [t.over, t.parts.length]), [[true, 1], [false, 1]]);
    assert.equal(agent.state, "ready");
});

test("what there is to choose is as it says, and what the user chose is so again", async () => {
    const [s] = sessions;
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
    assert.deepEqual(s.last.params, {sessionId: "new", configId: "model", value: "b"});
    await s.answers("session/set_config_option", options("b", "ask"));
    agent.set("mode", "auto");
    await s.answers("session/set_config_option", options("b", "auto"));
    s.updates("new", {sessionUpdate: "current_mode_update", currentModeId: "ask"}); // by itself
    assert.equal(values(), "b ask");

    agent.id = "new";
    agent.end();
    agent.connect();
    await sessions[1].greets();
    await sessions[1].answers("session/load", options("a", "ask"));
    assert.deepEqual(sessions[1].sent.filter((m) => m.method === "session/set_config_option").map((m) => m.params.value), ["b"]);
});

/** What's shown of the turns. @param {Agent} agent */
const shown = ({conversation: {turns}}) => turns.map((t) => ({text: t.text, files: t.files, over: t.over, parts: t.parts.map((p) => p.is === "did" ? p.call.title : "text" in p ? p.text : "")}));
/** Has the agent ask to be allowed something. @param {FakeSession} s @param {string} id */
const wants = (s, id) => s.says({id, method: "session/request_permission",
    params: {sessionId: "old", toolCall: {toolCallId: "t1", title: "Edit"}, options: [{optionId: "yes", name: "Allow", kind: "allow_once"}]}});

test("what went on without the client is as if it had been there, and it goes on from that", async () => {
    const [s] = sessions;
    await opened(s, "9:00");
    agent.ask("fix it", [{name: "a b.txt", text: "x"}]);
    await s.answers("session/list", {sessions: []});
    s.updates("old", says("On it."));

    // It's lost for a while, and what the user says meanwhile isn't.
    await s.lost();
    assert.ok(agent.away);
    wants(s, "p1");
    agent.ask("and the docs");
    assert.equal(agent.conversation.asks, undefined);
    await s.joins();
    assert.equal(agent.away, false);
    assert.ok(agent.conversation.asks, "it's told what it's asked");

    // Another comes to it anew, and is shown the same.
    const other = joined("old", s.id);
    other.connect();
    const again = sessions[1];
    Object.assign(again, {id: s.id, log: [...s.log]});
    await again.joins();
    assert.deepEqual(shown(other), shown(agent));
    assert.deepEqual([other.state, other.sessionId, other.name, other.conversation.title], ["working", "old", "Fake", agent.conversation.title]);
    assert.deepEqual(other.conversation.turns[0].files, [{name: "a b.txt", text: "x"}]);
    assert.ok(!again.sent.some((m) => !String(m.id).startsWith("~")), "nothing's asked of it again");

    // One of them answers, and for the other it's answered too.
    other.conversation.asks?.answer?.("yes");
    s.said("client", again.last);
    assert.equal(agent.conversation.asks, undefined);
    assert.equal(agent.state, "working");
    await s.answers("session/prompt", {stopReason: "end_turn"});
    assert.equal(s.last.params.prompt[0].text, "and the docs", "and what waited is asked");
    assert.deepEqual(agent.conversation.turns.map((t) => t.over), [true, false]);
});

test("what didn't get there is said again", async () => {
    const [s] = sessions;
    await s.greets();
    s.up = false;
    agent.open({sessionId: "old", cwd: "/src", title: "Old"});
    agent.ask("and then?");
    await s.lost();
    await s.joins();
    assert.equal(s.last.method, "session/load");
    await s.answers("session/load", {});
    assert.equal(s.last.params.prompt[0].text, "and then?");
    assert.equal(agent.conversation.title, "Old");
});

test("one that has ended since is started again, in its conversation", async () => {
    agent = joined("old", "ended");
    agent.connect();
    sessions[1].tells({type: "gone"});
    assert.equal(sessions.length, 3);
    assert.equal(agent.session, "");
    await sessions[2].greets();
    assert.equal(sessions[2].last.params.sessionId, "old");
});

test("one that's detached from goes on, and one that's closed doesn't for long", async () => {
    const [s] = sessions;
    await s.greets();
    let left = false;
    agent.addEventListener("left", () => (left = true));
    agent.detach();
    s.tells({type: "gone"});
    assert.ok(left);
    agent.leave();
    assert.deepEqual(s.told, ["detach", "bye"]);
    assert.notEqual(agent.state, "ended");
});

test("a session is one to keep once something's asked in it", async () => {
    const [s] = sessions;
    await s.greets();
    await s.answers("session/new", {sessionId: "new"});
    assert.deepEqual(s.told, []);
    agent.ask("why?");
    await settled();
    assert.deepEqual(s.told, ["used"]);
    assert.equal(s.last.method, "session/prompt");
});
