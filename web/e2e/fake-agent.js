// A coding agent for tests: it speaks the Agent Client Protocol on stdin and
// stdout, and what it does is by what it's asked.
import {createInterface} from "node:readline";

const send = (message) => process.stdout.write(JSON.stringify({jsonrpc: "2.0", ...message}) + "\n");
const update = (update) => send({method: "session/update", params: {sessionId: "s1", update}});
const say = (text) => update({sessionUpdate: "agent_message_chunk", content: {type: "text", text}});

let mode = "ask";
let edits = 0;
/** What to do with an answer to what it asked, by its id. */
const answers = new Map();
let cancel = () => {};

const turns = {
    "Explain this": (blocks) => {
        const about = blocks.find((b) => b.type === "resource")?.resource.text ?? "nothing";
        update({sessionUpdate: "agent_thought_chunk", content: {type: "text", text: "Hmm"}});
        update({sessionUpdate: "tool_call", toolCallId: "r1", title: "Read cache.go", kind: "read", status: "pending"});
        update({sessionUpdate: "tool_call_update", toolCallId: "r1", status: "completed", title: null});
        say("You ran:\n\n```\n" + about + "```\n\nIt says **no** in `cache.go`,");
        say(" as <b>it</b> [should](https://example.com/). Try:\n\n```sh\necho fixed\n```\n");
        return "end_turn";
    },
    edit: () => new Promise((resolve) => {
        const toolCallId = `e${++edits}`;
        const id = `p${edits}`;
        update({sessionUpdate: "tool_call", toolCallId, title: "Edit cache.go", kind: "edit", status: "pending",
            content: [{type: "diff", path: "cache.go", oldText: "a\n", newText: "b\n"}]});
        send({id, method: "session/request_permission", params: {sessionId: "s1", toolCall: {toolCallId}, options: [
            {optionId: "yes", name: "Allow", kind: "allow_once"}, {optionId: "no", name: "Deny", kind: "reject_once"}]}});
        answers.set(id, ({outcome}) => {
            say(`Answered ${outcome.optionId ?? outcome.outcome}, in ${mode}.`);
            update({sessionUpdate: "tool_call_update", toolCallId, status: outcome.optionId === "yes" ? "completed" : "failed"});
            resolve(outcome.outcome === "cancelled" ? "cancelled" : "end_turn");
        });
    }),
    wait: () => new Promise((resolve) => {
        say("Looking");
        cancel = () => resolve("cancelled");
    }),
    exit: () => process.exit(3),
};

createInterface({input: process.stdin}).on("line", async (line) => {
    const {id, method, params, result} = JSON.parse(line);
    switch (method) {
        case undefined: return answers.get(id)(result);
        case "initialize":
            return send({id, result: {protocolVersion: 1, agentCapabilities: {promptCapabilities: {embeddedContext: true}}, agentInfo: {name: "fake", title: "Fake"}}});
        case "session/new":
            if (process.env.SIGNED_OUT) return send({id, error: {code: -32000, message: "Authentication required"}});
            return send({id, result: {sessionId: "s1", modes: {currentModeId: mode, availableModes: [{id: "ask", name: "Ask first"}, {id: "auto", name: "Auto"}]}}});
        case "session/set_mode":
            mode = params.modeId;
            return send({id, result: {}});
        case "session/cancel": return cancel();
        case "session/prompt": {
            const turn = turns[params.prompt.at(-1).text];
            return send({id, result: {stopReason: await turn(params.prompt)}});
        }
    }
});
