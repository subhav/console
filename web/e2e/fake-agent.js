// A coding agent for tests: it speaks the Agent Client Protocol on stdin and
// stdout, and what it does is by what it's asked. As Claude's does, it keeps
// its conversations, in the user's home, for one started later to go on with.
import {execSync} from "node:child_process";
import {existsSync, readFileSync, writeFileSync} from "node:fs";
import {homedir} from "node:os";
import {join} from "node:path";
import {createInterface} from "node:readline";

/**
 * The conversations: what was sent of each, to send again.
 * @type {Record<string, {cwd: string, title: string, updatedAt: string, updates: any[]}>}
 */
const store = join(homedir(), ".fake-agent.json");
const kept = () => existsSync(store) ? JSON.parse(readFileSync(store, "utf8")) : {};
const keep = (id, change) => {
    const all = kept();
    all[id] = {...all[id], ...change, updatedAt: new Date().toISOString()};
    writeFileSync(store, JSON.stringify(all));
};

let session = "", cwd = "";
/** What's been sent of the turn. */
let sent = [];
const send = (message) => process.stdout.write(JSON.stringify({jsonrpc: "2.0", ...message}) + "\n");
const update = (update) => {
    sent.push(update);
    send({method: "session/update", params: {sessionId: session, update}});
};
const say = (text) => update({sessionUpdate: "agent_message_chunk", content: {type: "text", text}});

let mode = "ask";
/** How to read the user's shell. */
let reads = "";
let calls = Date.now();
/** What to do with an answer to what it asked, by its id. */
const answers = new Map();
let cancel = () => {};

/** Does something. */
const does = (kind, title, more = {}) => {
    const toolCallId = `t${++calls}`;
    update({sessionUpdate: "tool_call", toolCallId, title, kind, status: "pending", ...more});
    return toolCallId;
};
const did = (toolCallId, more = {}, status = "completed") => update({sessionUpdate: "tool_call_update", toolCallId, status, ...more});
const read = (path) => did(does("read", `Read ${path}`, {locations: [{path}]}));
/** Runs a command, whose output comes in parts. */
const runs = (command, parts, exit_code = 0) => {
    const id = does("execute", command, {rawInput: {command}, content: [{type: "content", content: {type: "text", text: "What it's for"}}]});
    for (const data of parts) update({sessionUpdate: "tool_call_update", toolCallId: id, status: "in_progress", _meta: {terminal_output_delta: {terminal_id: id, data}}});
    if (exit_code !== null) did(id, {_meta: {terminal_exit: {terminal_id: id, exit_code, signal: null}}}, exit_code ? "failed" : "completed");
    return id;
};
/** Asks to do something it has said it does; the outcome. */
const asks = (toolCallId, options = [["no", "Deny", "reject_once"], ["always", "Always Allow", "allow_always"], ["yes", "Allow", "allow_once"]]) => {
    send({id: toolCallId, method: "session/request_permission", params: {sessionId: session, toolCall: {toolCallId},
        options: options.map(([optionId, name, kind]) => ({optionId, name, kind}))}});
    return new Promise((resolve) => answers.set(toolCallId, ({outcome}) => resolve(outcome)));
};
const waits = () => new Promise((resolve) => cancel = () => resolve("cancelled"));

const FIX = {path: "cache/cache.go", oldText: "\te, ok := c.m[k]\n\treturn e.value, ok\n}\n", newText: "\te, ok := c.m[k]\n\tif !ok || c.now().After(e.expires) {\n\t\treturn nil, false\n\t}\n\treturn e.value, true\n}\n"};

const turns = {
    "Explain this": (blocks) => {
        const about = blocks.find((b) => b.type === "resource")?.resource.text ?? "nothing\n";
        update({sessionUpdate: "agent_thought_chunk", content: {type: "text", text: "Hmm"}});
        did(does("read", "Read cache.go"), {title: null});
        say("You ran:\n\n```\n" + about + "```\n\nIt says **no** in `cache.go`,");
        say(" as <b>it</b> [should](https://example.com/). Try:\n\n```sh\necho fixed\n```\n");
    },
    // Several things, one of which it needs allowed.
    "Fix this": async () => {
        read("cache/cache.go");
        read("cache/cache_test.go");
        say("`Get` never compares an entry’s expiry with the time.");
        did(does("edit", "Edit cache/cache.go", {content: [{type: "diff", ...FIX}]}));
        runs("go test ./cache", ["ok  \texample/cache\t0.004s\n"]);
        const id = does("execute", "git push origin fix-expiry", {rawInput: {command: "git push origin fix-expiry"}});
        const outcome = await asks(id);
        if (outcome.optionId !== "yes") {
            did(id, {}, "failed");
            return outcome.outcome === "cancelled" ? "cancelled" : void say("Not pushed, then.");
        }
        did(id, {_meta: {terminal_output: {terminal_id: id, data: " * [new branch]      fix-expiry -> fix-expiry\n"}, terminal_exit: {terminal_id: id, exit_code: 0}}});
        say("Expired entries are no longer returned, and `TestExpire` passes. I’ve pushed it as `fix-expiry`.");
    },
    "Test everything": async () => {
        say("Running all of it.");
        runs("go test ./...", [Array.from({length: 40}, (_, i) => `\x1b[32mok\x1b[0m  \texample/p${i}\t0.012s\n`).join(""), "FAIL\n"], 1);
        const id = runs("go vet ./...", ["10%\r50%"], null);
        const why = await waits();
        did(id, {}, "failed");
        return why;
    },
    // Reads what the user ran, as it was told it can.
    "Look at my shell": (blocks) => {
        say(blocks.some((b) => b.resource?.uri === "console:shell") ? "Told how." : "Knew how.");
        const list = execSync(reads, {encoding: "utf8"});
        runs(reads, [list]);
        const failed = list.match(/^\S+\/(\d+) +exit [1-9]/m)[1];
        runs(`${reads}/${failed} | tail -20`, [execSync(`${reads}/${failed}`, {encoding: "utf8"})]);
        runs(`${reads}/${failed} | grep no`, ["no\n"]);
        say(`It was ${failed}.`);
    },
    edit: async () => {
        const id = does("edit", "Edit cache.go", {content: [{type: "diff", path: "cache.go", oldText: "a\n", newText: "b\n"}]});
        const outcome = await asks(id, [["yes", "Allow", "allow_once"], ["no", "Deny", "reject_once"]]);
        did(id, {}, outcome.optionId === "yes" ? "completed" : "failed");
        say(`Answered ${outcome.optionId ?? outcome.outcome}, in ${mode}.`);
        if (outcome.outcome === "cancelled") return "cancelled";
    },
    wait: () => {
        say("Looking");
        return waits();
    },
    exit: () => process.exit(3),
};

const modes = () => ({currentModeId: mode, availableModes: [{id: "ask", name: "Ask first"}, {id: "auto", name: "Auto"}]});
let made = 0;
const fresh = () => `s${Date.now()}-${++made}`;

createInterface({input: process.stdin}).on("line", async (line) => {
    const {id, method, params, result} = JSON.parse(line);
    switch (method) {
        case undefined: return answers.get(id)(result);
        case "initialize":
            return send({id, result: {protocolVersion: 1, agentCapabilities: {
                loadSession: true, sessionCapabilities: {list: {}}, promptCapabilities: {embeddedContext: true},
            }, agentInfo: {name: "fake", title: "Fake Agent"}}});
        case "session/new":
            if (process.env.SIGNED_OUT) return send({id, error: {code: -32000, message: "Authentication required"}});
            [session, cwd] = [fresh(), params.cwd];
            return send({id, result: {sessionId: session, modes: modes()}});
        case "session/list": {
            const sessions = Object.entries(kept()).map(([sessionId, {cwd, title, updatedAt}]) => ({sessionId, cwd, title, updatedAt}))
                .filter((s) => !params.cwd || s.cwd === params.cwd).sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
            return send({id, result: {sessions}});
        }
        case "session/load": {
            const had = kept()[params.sessionId];
            if (!had) return send({id, error: {code: -32002, message: "Resource not found"}});
            [session, cwd] = [params.sessionId, params.cwd];
            for (const update of had.updates) send({method: "session/update", params: {sessionId: session, update}});
            return send({id, result: {modes: modes()}});
        }
        case "session/set_mode":
            mode = params.modeId;
            return send({id, result: {}});
        case "session/cancel": return cancel();
        case "session/prompt": {
            const {text} = params.prompt.at(-1);
            // As Claude's says what was asked: a resource by its address, and what was in it after.
            const about = params.prompt.flatMap((b) => b.type === "resource" ? [b.resource] : []);
            reads = about.find((a) => a.uri === "console:shell")?.text.match(/`([^`]+)`/)[1] ?? reads;
            const asked = [...about.map((a) => a.uri), text, ...about.map((a) => `\n<context ref="${a.uri}">\n${a.text}\n</context>`)];
            const {updates = [], title = text} = kept()[session] ?? {};
            const messageId = `u${Date.now()}`;
            sent = asked.map((text) => ({sessionUpdate: "user_message_chunk", messageId, content: {type: "text", text}}));
            keep(session, {cwd, title, updates: [...updates, ...sent]});
            const stopReason = await (turns[text] ?? (() => say(`You said: ${text}`)))(params.prompt) ?? "end_turn";
            keep(session, {cwd, title, updates: [...updates, ...sent]});
            send({method: "session/update", params: {sessionId: session, update: {sessionUpdate: "session_info_update", title}}});
            return send({id, result: {stopReason}});
        }
    }
});
