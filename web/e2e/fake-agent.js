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
/** What there is to choose, but for the mode: the effort goes with the model. */
let model = "big", effort = "high";
const picks = (id, category, name, currentValue, all) => ({id, category, name, type: "select", currentValue, options: all.map(([value, name, description]) => ({value, name, description}))});
const settings = () => [
    picks("model", "model", "Model", model, [["big", "Big", "For most things"], ["small", "Small", "Quick answers"]]),
    ...model === "big" ? [picks("effort", "thought_level", "Effort", effort, [["low", "Low"], ["high", "High"]])] : [],
    picks("fast", "speed", "Fast mode", "off", [["off", "Off"], ["on", "On"]]),
    picks("mode", "mode", "Mode", mode, [["ask", "Ask first"], ["auto", "Auto"]]),
];
const commands = [
    {name: "compact", description: "Make room, by a summary of it so far", input: {hint: "[what to keep]"}},
    {name: "context", description: "What takes up its memory"},
    {name: "review", description: "Review a change", input: {hint: "<pull request>"}},
];
let calls = Date.now();
/** What to do with an answer to what it asked, by its id. */
const answers = new Map();
/** How to read the shell beside it, once it's been told. */
let how = "";
let cancel = () => {};

/** What it has said it does, by its id. */
const titles = new Map();
/** Does something. */
const does = (kind, title, more = {}) => {
    const toolCallId = `t${++calls}`;
    titles.set(toolCallId, title);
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
    send({id: toolCallId, method: "session/request_permission", params: {sessionId: session, toolCall: {toolCallId, title: titles.get(toolCallId)},
        options: options.map(([optionId, name, kind]) => ({optionId, name, kind}))}});
    return new Promise((resolve) => answers.set(toolCallId, ({outcome}) => resolve(outcome)));
};
/** Asks the user something, by a form of these; the answers, or none. */
const wants = (message, properties, required = [], more = {}) => {
    const id = `f${++calls}`;
    send({id, method: "elicitation/create", params: {mode: "form", sessionId: session, message, requestedSchema: {type: "object", properties, required}, ...more}});
    return new Promise((resolve) => answers.set(id, resolve));
};
const oneOf = (...all) => all.map(([title, description]) => ({const: title, title, description}));
/** Asks the user to open a page; what they did. */
const opens = (message, url) => {
    const id = `u${++calls}`;
    send({id, method: "elicitation/create", params: {mode: "url", sessionId: session, message, url, elicitationId: id}});
    return new Promise((resolve) => answers.set(id, resolve));
};
const waits = () => new Promise((resolve) => cancel = () => resolve("cancelled"));

const FIX = {path: "cache/cache.go", oldText: "\te, ok := c.m[k]\n\treturn e.value, ok\n}\n", newText: "\te, ok := c.m[k]\n\tif !ok || c.now().After(e.expires) {\n\t\treturn nil, false\n\t}\n\treturn e.value, true\n}\n"};

/** Pictures of a pixel. */
const PIXELS = {
    red: "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC",
    green: "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGNgaGAAAAEEAIFw9selAAAAAElFTkSuQmCC",
    blue: "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGNgYPgPAAEDAQAIicLsAAAAAElFTkSuQmCC",
};

const turns = {
    // By how it's told to, the first time.
    "What did I run?": (files) => {
        how = files.map((b) => b.resource?.text.match(/run: (.*)/)?.[1]).find(Boolean) ?? how;
        say(how ? execSync(how, {encoding: "utf8"}).trim().split("\n").map((line) => `    ${line}`).join("\n") : "I can’t see.");
    },
    "Explain this": () => {
        update({sessionUpdate: "agent_thought_chunk", content: {type: "text", text: "Hmm"}});
        did(does("read", "Read cache.go"), {title: null});
        say("It says **no** in `cache.go`,");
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
    "Read it all": () => {
        send({method: "session/update", params: {sessionId: session, update: {sessionUpdate: "usage_update", used: 86000, size: 200000}}});
        say("Not half full.");
    },
    "Read more": () => {
        send({method: "session/update", params: {sessionId: session, update: {sessionUpdate: "usage_update", used: 172000, size: 200000}}});
        say("Nearly full.");
    },
    "Test everything": async () => {
        say("Running all of it.");
        runs("go test ./...", [Array.from({length: 40}, (_, i) => `\x1b[32mok\x1b[0m  \texample/p${i}\t0.012s\n`).join(""), "FAIL\n"], 1);
        const id = runs("go vet ./...", ["10%\r50%"], null);
        const why = await waits();
        did(id, {}, "failed");
        return why;
    },
    edit: async () => {
        const id = does("edit", "Edit cache.go", {content: [{type: "diff", path: "cache.go", oldText: "a\n", newText: "b\n"}]});
        const outcome = await asks(id, [["yes", "Allow", "allow_once"], ["no", "Deny", "reject_once"]]);
        did(id, {}, outcome.optionId === "yes" ? "completed" : "failed");
        say(`Answered ${outcome.optionId ?? outcome.outcome}, in ${mode}.`);
        if (outcome.outcome === "cancelled") return "cancelled";
    },
    // One choice, as Claude's adapter has it.
    "Which way?": async () => {
        const {action, content} = await wants("Should Len count entries that have expired?", {
            question_0: {type: "string", title: "Len", oneOf: oneOf(["No, only what Get would return", "The number on the status page goes down a little."], ["Yes, all that are in memory", "As it is now."])},
            question_0_custom: {type: "string", title: "Other", description: "Type your own answer"},
        });
        say(`${action}: ${JSON.stringify(content)}`);
        if (action === "cancel") return "cancelled";
    },
    "Ask me everything": async () => {
        const {action, content} = await wants("Before I start:", {
            db: {type: "string", title: "Which database?", oneOf: oneOf(["Postgres"], ["SQLite"])},
            on: {type: "array", title: "Which systems?", items: {anyOf: oneOf(["Linux"], ["macOS"], ["Windows"])}},
            tries: {type: "integer", title: "How many tries?", default: 3},
            sure: {type: "boolean", title: "Keep the old one"},
        }, ["db"]);
        say(`${action}: ${JSON.stringify(content)}`);
    },
    wait: () => {
        update({sessionUpdate: "plan", entries: [{content: "Read it", status: "completed"}, {content: "Make Len agree", status: "in_progress"}, {content: "Test it", status: "pending"}]});
        say("Looking");
        return waits();
    },
    // Something that takes till there's a file, done.
    "Take a while": async () => {
        say("On it.");
        while (!existsSync(join(homedir(), "done"))) await new Promise((resolve) => setTimeout(resolve, 20));
        say("There.");
    },
    // Pictures: read, come of a tool as Codex has them, and said; and one that isn't its own.
    "Draw it": () => {
        const [read, made, said] = [PIXELS.red, PIXELS.green, PIXELS.blue];
        did(does("read", "Read shot.png", {locations: [{path: "/tmp/shot.png"}]}), {content: [{type: "content", content: {type: "image", mimeType: "image/png", data: read}}]});
        did(does("other", "Take a screenshot"), {content: [{type: "content", content: {type: "resource_link", name: "image", uri: `data:image/png;base64,${made}`}}]});
        update({sessionUpdate: "agent_message_chunk", content: {type: "image", mimeType: "image/png", data: said}});
        say("Here it is. ![Elsewhere](https://example.com/a.png)");
    },
    // Files, named in each of the ways there are.
    "Where is it?": () => {
        read(`${cwd}/deep/cache.go`);
        runs("go vet ./...", ["deep/cache.go:2:1: unused\n"], 1);
        say("In `cache.go`, at [its end](deep/cache.go:3), as cache.go:2 says. Not `os.Exit`, nor `deep/none.go`.");
    },
    "Think first": () => {
        for (const text of ["If the clock is ", "moved in a test,\n\n- it's **stale**"]) update({sessionUpdate: "agent_thought_chunk", content: {type: "text", text}});
        say(`By ${model}, at ${effort}.`);
    },
    "Sign in": async () => say(`Page: ${JSON.stringify(await opens("Authenticate with MCP server tracker", process.env.PAGE ?? "https://example.com/authorize?client=1"))}`),
    // Someone asks it something from their phone meanwhile.
    "While I'm out": async () => {
        say("On it.");
        update({sessionUpdate: "user_message_chunk", messageId: "phone", content: {type: "text", text: "And the docs?"}});
        say("Those too.");
        await waits();
    },
    "/context": () => say("12% is used."),
    exit: () => process.exit(3),
};

let made = 0;
const fresh = () => `s${Date.now()}-${++made}`;

createInterface({input: process.stdin}).on("line", async (line) => {
    const {id, method, params, result} = JSON.parse(line);
    switch (method) {
        case undefined: return answers.get(id)(result);
        case "initialize":
            return send({id, result: {protocolVersion: 1, agentCapabilities: {
                loadSession: true, sessionCapabilities: {list: {}}, promptCapabilities: {embeddedContext: true, image: true},
            }, agentInfo: {name: "fake", title: "Fake Agent"}}});
        case "session/new":
            if (process.env.SIGNED_OUT) return send({id, error: {code: -32000, message: "Authentication required"}});
            [session, cwd] = [fresh(), params.cwd];
            send({method: "session/update", params: {sessionId: session, update: {sessionUpdate: "available_commands_update", availableCommands: commands}}});
            return send({id, result: {sessionId: session, configOptions: settings()}});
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
            send({method: "session/update", params: {sessionId: session, update: {sessionUpdate: "available_commands_update", availableCommands: commands}}});
            return send({id, result: {configOptions: settings()}});
        }
        case "session/set_config_option":
            if (params.configId === "mode") mode = params.value;
            else if (params.configId === "model") model = params.value;
            else if (params.configId === "effort") effort = params.value;
            return send({id, result: {configOptions: settings()}});
        case "session/cancel": return cancel();
        case "session/prompt": {
            const {text = "nothing"} = params.prompt.findLast((b) => b.type === "text") ?? {};
            const files = params.prompt.filter((b) => b.type !== "text");
            // As Claude's says what was asked: a text by its address, and what was in it after.
            const asked = [...params.prompt.map((b) => b.resource ? {type: "text", text: b.resource.uri} : b),
                ...files.filter((b) => b.resource).map(({resource: r}) => ({type: "text", text: `\n<context ref="${r.uri}">\n${r.text}\n</context>`}))];
            const {updates = [], title = text} = kept()[session] ?? {};
            const messageId = `u${Date.now()}`;
            sent = asked.map((content) => ({sessionUpdate: "user_message_chunk", messageId, content}));
            keep(session, {cwd, title, updates: [...updates, ...sent]});
            const stopReason = await (turns[text] ?? (() => say(`You said: ${text}${files.map((b) => `, with ${b.resource ? `${b.resource.uri} (${b.resource.text.length})` : b.mimeType}`).join("")}`)))(files) ?? "end_turn";
            keep(session, {cwd, title, updates: [...updates, ...sent]});
            send({method: "session/update", params: {sessionId: session, update: {sessionUpdate: "session_info_update", title}}});
            return send({id, result: {stopReason}});
        }
    }
});
