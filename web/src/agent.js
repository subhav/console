/**
 * A conversation with a coding agent on the shell's host, over the Agent
 * Client Protocol (https://agentclientprotocol.com): JSON-RPC, a message each
 * way at a time, which the app only relays (cmd/console/app/agent.go). What's
 * here is the client's side of what we use of it: asking, what the agent
 * says and does, and what it needs allowed. It's given no files or
 * terminals of ours: it has the host's own.
 */

/**
 * @typedef {{type: "text", text: string} | {type: "resource", resource: {uri: string, mimeType: string, text: string}}} Block
 *     a part of what's asked
 *
 * @typedef {object} ToolCall something the agent does, as it says it
 * @property {string} toolCallId
 * @property {string} [title]
 * @property {"pending" | "in_progress" | "completed" | "failed"} [status]
 * @property {({type: "content", content: {type: string, text?: string}} | {type: "diff", path: string, oldText?: string | null, newText: string} | {type: "terminal" | "other"})[]} [content]
 *
 * @typedef {{optionId: string, name: string, kind: string}} Option an answer to a request for permission
 *
 * @typedef {{is: "asked", text: string, about: About | null}
 *     | {is: "said", text: string, message?: string}
 *     | {is: "did", call: ToolCall, options?: Option[], answer?: (id?: string) => void}
 *     | {is: "note", text: string}} Entry
 *     a part of the conversation. What was did has options while it waits to be allowed
 *
 * @typedef {{id: number, input: string, dir: string, exitCode?: number, output: string}} About
 *     a command of the shell's, that a question is about
 *
 * @typedef {{currentModeId: string, availableModes: {id: string, name: string, description?: string}[]}} Modes
 *     how much it does without asking, and the like, as it names them
 */

/** The version of the protocol that's spoken here. */
const VERSION = 1;
/** Its error for one who isn't signed in. */
const SIGN_IN = -32000;
/** How much of a command's output it's given: the end of it. */
const MOST = 100_000;

/** An error the agent answered with. */
class AgentError extends Error {
    /** @param {{code: number, message: string}} error */
    constructor({code, message}) {
        super(message);
        this.code = code;
    }
}

/** Says "change" as anything of it does. */
export class Agent extends EventTarget {
    /**
     * @param {URL} url the WebSocket to one that starts
     * @param {string} dir the folder it works in
     */
    constructor(url, dir) {
        super();
        this.dir = dir;
        /** @type {Entry[]} */
        this.entries = [];
        /** @type {"starting" | "ready" | "working" | "ended"} */
        this.state = "starting";
        this.name = "Agent";
        /** @type {Modes | null} */
        this.modes = null;
        /** Whether it takes text as a file beside the question, not in it. */
        this.embeds = false;
        /** The conversation's name, for it. */
        this.sessionId = "";
        this.lastId = 0;
        /** @type {Map<number, {resolve: (result: any) => void, reject: (e: Error) => void}>} what it hasn't answered yet */
        this.waiting = new Map();
        this.ws = new WebSocket(url);
        this.ws.onmessage = (e) => this.receive(JSON.parse(e.data));
        this.ws.onclose = () => this.end("The agent has ended.");
    }

    get ended() {
        return this.state === "ended";
    }

    changed() {
        this.dispatchEvent(new Event("change"));
    }

    /** It's over, for why, unless that's been said. @param {string} [why] */
    end(why) {
        if (this.ended) return;
        this.state = "ended";
        this.deny();
        if (why) this.entries.push({is: "note", text: why});
        for (const {reject} of this.waiting.values()) reject(new Error(why));
        this.waiting.clear();
        this.ws.close();
        this.changed();
    }

    /** @param {any} message of JSON-RPC, or the app's own, which has a type */
    receive(message) {
        const {type, id, method, params, result, error} = message;
        if (type === "agent") this.start().catch((e) => this.end(whyNot(e)));
        else if (type === "error") this.end(message.message);
        else if (method && id !== undefined) this.asked(id, method, params);
        else if (method === "session/update") this.update(params.update);
        else if (!method) {
            const asked = this.waiting.get(id);
            this.waiting.delete(id);
            if (error) asked?.reject(new AgentError(error));
            else asked?.resolve(result);
        }
    }

    /** @param {object} message */
    send(message) {
        if (this.ws.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify({jsonrpc: "2.0", ...message}));
    }

    /**
     * Asks something of the agent, and waits for the answer.
     * @param {string} method @param {object} params
     * @returns {Promise<any>}
     */
    request(method, params) {
        const id = ++this.lastId;
        this.send({id, method, params});
        return new Promise((resolve, reject) => this.waiting.set(id, {resolve, reject}));
    }

    async start() {
        const {protocolVersion, agentInfo, agentCapabilities} = await this.request("initialize", {
            protocolVersion: VERSION, clientCapabilities: {}, clientInfo: {name: "raggedy-console", title: "Raggedy Console", version: "0"},
        });
        if (protocolVersion !== VERSION) throw new Error(`The agent speaks version ${protocolVersion} of its protocol, and the console ${VERSION}.`);
        this.name = agentInfo?.title || agentInfo?.name || this.name;
        this.embeds = Boolean(agentCapabilities?.promptCapabilities?.embeddedContext);
        const {sessionId, modes} = await this.request("session/new", {cwd: this.dir, mcpServers: []});
        this.sessionId = sessionId;
        this.modes = modes ?? null;
        this.state = "ready";
        this.changed();
        this.dispatchEvent(new Event("ready"));
    }

    /**
     * Asks a question, once it's ready for one.
     * @param {string} text
     * @param {About | null} about
     */
    async ask(text, about) {
        this.state = "working";
        this.entries.push({is: "asked", text, about});
        this.changed();
        const prompt = [...about ? [this.context(about)] : [], {type: "text", text}];
        try {
            const {stopReason} = await this.request("session/prompt", {sessionId: this.sessionId, prompt});
            const why = STOPPED[stopReason];
            if (why) this.entries.push({is: "note", text: why});
        } catch (e) {
            if (this.ended) return;
            this.entries.push({is: "note", text: whyNot(e)});
        }
        this.deny();
        this.state = "ready";
        this.changed();
        this.dispatchEvent(new Event("ready"));
    }

    /** What it's told of a command. @param {About} about @returns {Block} */
    context({id, input, dir, exitCode, output}) {
        const cut = output.length > MOST;
        const text = `Run in ${dir}${exitCode === undefined ? "" : `, with exit status ${exitCode}`}:\n\n$ ${input}\n${cut ? "[the start of its output is left out]\n" : ""}${output.slice(-MOST)}`;
        return this.embeds ? {type: "resource", resource: {uri: `console:command/${id}`, mimeType: "text/plain", text}} : {type: "text", text};
    }

    /** Stops what it's doing. */
    cancel() {
        if (this.state !== "working") return;
        this.send({method: "session/cancel", params: {sessionId: this.sessionId}});
        this.deny();
        this.changed();
    }

    /** What still waits to be allowed won't be. */
    deny() {
        for (const e of this.entries) if (e.is === "did") e.answer?.();
    }

    /** @param {string} modeId */
    async setMode(modeId) {
        if (!this.modes) return;
        const was = this.modes;
        this.modes = {...was, currentModeId: modeId};
        this.changed();
        try {
            await this.request("session/set_mode", {sessionId: this.sessionId, modeId});
        } catch (e) {
            this.modes = was;
            this.entries.push({is: "note", text: whyNot(e)});
            this.changed();
        }
    }

    /** It asks something of us. @param {string | number} id @param {string} method @param {any} params */
    asked(id, method, params) {
        if (method !== "session/request_permission") {
            this.send({id, error: {code: -32601, message: `the console has no ${method}`}});
            return;
        }
        const entry = this.did(params.toolCall);
        entry.answer?.(); // to what it asked of the same before
        entry.options = params.options;
        entry.answer = (optionId) => {
            entry.options = entry.answer = undefined;
            this.send({id, result: {outcome: optionId === undefined ? {outcome: "cancelled"} : {outcome: "selected", optionId}}});
            this.changed();
        };
        this.changed();
    }

    /**
     * What it says of something it does: what's new of it, if it has before.
     * @param {ToolCall} call
     */
    did(call) {
        // What it leaves as it was, it may say as null.
        const said = /** @type {ToolCall} */ (Object.fromEntries(Object.entries(call).filter(([, v]) => v !== null)));
        for (const e of this.entries) {
            if (e.is !== "did" || e.call.toolCallId !== call.toolCallId) continue;
            e.call = {...e.call, ...said};
            return e;
        }
        /** @type {Extract<Entry, {is: "did"}>} */
        const entry = {is: "did", call: said};
        this.entries.push(entry);
        return entry;
    }

    /** @param {any} update */
    update(update) {
        switch (update.sessionUpdate) {
            case "agent_message_chunk": {
                if (update.content.type !== "text") return;
                const last = this.entries.at(-1);
                const message = update.messageId ?? undefined;
                if (last?.is === "said" && last.message === message) last.text += update.content.text;
                else this.entries.push({is: "said", text: update.content.text, message});
                break;
            }
            case "tool_call":
            case "tool_call_update":
                this.did(update);
                break;
            case "current_mode_update":
                if (this.modes) this.modes = {...this.modes, currentModeId: update.currentModeId};
                break;
            default:
                return; // its thoughts, plans and commands, which aren't shown
        }
        this.changed();
    }
}

/** Why a turn ended, if not because it was done. @type {Record<string, string>} */
const STOPPED = {
    cancelled: "Stopped",
    refusal: "The agent won’t answer that, and has forgotten it was asked.",
    max_tokens: "The answer got too long.",
    max_turn_requests: "The agent took as many steps as it may at once.",
};

/** @param {unknown} e */
function whyNot(e) {
    if (e instanceof AgentError && e.code === SIGN_IN) return "The agent isn’t signed in. Sign in with its own program in the shell, such as claude, and then try again.";
    return e instanceof Error ? e.message : String(e);
}

/**
 * What a tool call would do, to read before it's allowed: the text it has,
 * and lines it changes, as a diff.
 * @param {ToolCall} call
 */
export function details({content = []}) {
    const lines = (/** @type {string} */ mark, /** @type {string} */ text) => text.replace(/\n$/, "").split("\n").map((l) => mark + l).join("\n");
    return content.map((c) => {
        if (c.type === "content") return c.content.text ?? "";
        if (c.type !== "diff") return "";
        return [c.path, ...c.oldText ? [lines("-", c.oldText)] : [], lines("+", c.newText)].join("\n");
    }).filter(Boolean).join("\n\n");
}
