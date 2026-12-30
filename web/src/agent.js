/**
 * A coding agent on the shell's host, and a conversation with it, over the
 * Agent Client Protocol (https://agentclientprotocol.com): JSON-RPC, a message
 * each way at a time, which the app only relays (cmd/console/app/agent.go).
 * What's here is the client's side of what we use of it: the conversations
 * there have been, asking, what the agent says and does, and what it needs
 * allowed. It's given no files or terminals of ours: it has the host's own.
 *
 * A conversation is turns: what the user asks, and all the agent does about it.
 */
import {blockOf, partOf, pictureOf} from "./agent-files.js";
import {formOf} from "./agent-form.js";
import {readMessage} from "./message.js";

/**
 * @typedef {{type: "content", content: import("./agent-files.js").Content} | {type: "diff", path: string, oldText?: string | null, newText: string} | {type: "terminal"}} Content
 *
 * @typedef {object} ToolCall something the agent does, as it says it
 * @property {string} toolCallId
 * @property {string} [title]
 * @property {"read" | "edit" | "delete" | "move" | "search" | "execute" | "think" | "fetch" | "switch_mode" | "other"} [kind]
 * @property {"pending" | "in_progress" | "completed" | "failed"} [status]
 * @property {Content[]} [content]
 * @property {{path: string, line?: number | null}[]} [locations]
 * @property {any} [rawInput]
 *
 * @typedef {{optionId: string, name: string, kind: string}} Option an answer to a request for permission
 *
 * @typedef {{is: "said", text: string, message?: string}} Said
 * @typedef {object} Did
 * @property {"did"} is
 * @property {ToolCall} call
 * @property {string} output a command's
 * @property {number} [exitCode] a command's, if it's known
 * @property {number} [began] when, in ms; unless that was before we came to it
 * @property {number} [ended]
 * @property {Option[]} [options] while it waits to be allowed
 * @property {import("./agent-form.js").Form} [form] while it waits for answers to these
 * @property {{message: string, url: string}} [page] while it waits for the user to open this
 * @property {string | number} [asked] what it calls its asking, of any
 * @property {(answer?: string | import("./agent-form.js").Answers | null) => void} [answer]
 *     with an option, or what was filled in, or null to say no more than that one won't; or none, to call it off
 * @property {string} [answered] what was, in words, to a form
 *
 * @typedef {{is: "thought", text: string, message?: string}} Thought
 *
 * @typedef {Said | Thought | Did | {is: "note", text: string} | {is: "drew", picture: import("./agent-files.js").Picture}} Part
 *
 * @typedef {{text: string, files: import("./agent-files.js").Attachment[]}} Question
 *
 * @typedef {{content: string, status: "pending" | "in_progress" | "completed"}} Step of what it plans to do
 *
 * @typedef {object} TurnFields
 * @property {string} [message] the question's, by its id, if it was asked before
 * @property {Part[]} parts
 * @property {Step[]} [plan] as it last said
 * @property {boolean} over
 * @property {number} [began]
 * @property {number} [ended]
 * @property {number} version counts what has changed of it, to draw it again
 * @typedef {Question & TurnFields} Turn
 *
 * @typedef {object} Setting something of how it works that's the user's to choose, as it names it
 * @property {string} id "" for the mode, of an agent that has only that
 * @property {string} name
 * @property {string} [kind] what it's about: "model", "thought_level", "mode", or something else
 * @property {string} value
 * @property {{value: string, name: string, about?: string}[]} choices
 *
 * @typedef {{name: string, about: string, hint: string}} Command one it takes, as /name, and what may follow
 *
 * @typedef {{sessionId: string, cwd: string, title?: string | null, updatedAt?: string | null}} Past
 *     a conversation there has been, with this console or not
 */

/** The version of the protocol that's spoken here. */
const VERSION = 1;
/** Its error for one who isn't signed in. */
const SIGN_IN = -32000;

/** An error the agent answered with. */
class AgentError extends Error {
    /** @param {{code: number, message: string, data?: any}} error */
    constructor({code, message, data}) {
        super(typeof data?.details === "string" ? data.details : message);
        this.code = code;
        /** Whether another program has the conversation open. */
        this.held = data?.reason === "thread_active_writer";
    }
}

/** Says "change" as anything of it does. */
export class Agent extends EventTarget {
    /**
     * @param {(dir: string) => ReturnType<typeof import("./app.js").connect>} reach a connection to one that starts in a folder
     * @param {string} dir that folder; "" for the usual one
     * @param {string} [id] a conversation of ours to go on with; or it's a new one
     */
    constructor(reach, dir, id = "") {
        super();
        this.reach = reach;
        this.dir = dir;
        /** The user's home folder there. */
        this.home = "";
        /** The host's name, if the user is at another. */
        this.host = "";
        /** @type {import("./protocol").Host} what its host says of itself */
        this.about = {type: "host"};
        /** @type {Set<string>} the files it has read or changed, by their paths as it has them, the last last */
        this.touched = new Set();
        this.id = id;
        this.name = "Agent";
        /** @type {"starting" | "ready" | "working" | "ended"} */
        this.state = "starting";
        /** Why it ended. */
        this.problem = "";
        /** @type {Turn[]} */
        this.turns = [];
        /** @type {Question[]} what's to be asked once it can be */
        this.queue = [];
        this.title = "";
        /** @type {Setting[]} */
        this.settings = [];
        /** @type {Map<string, string>} the settings that the user has chosen in this conversation, by their ids */
        this.chosen = new Map();
        /** @type {Command[]} */
        this.commands = [];
        /** @type {Past[]} the conversations there have been in its folder, the last first */
        this.recent = [];
        /** @type {string[]} the folders there have been any in, the last first */
        this.dirs = [];
        /** What it can do, of what not all can. */
        this.can = {list: false, load: false, see: true, embed: true};
        /** What it calls the conversation that's shown. */
        this.sessionId = "";
        /** When the conversation last changed, as it says, as of what's shown. */
        this.asOf = "";
        /** Whether it's being asked if that has changed since. */
        this.checking = false;
        /** Whether it's telling us of what was before. */
        this.replaying = false;
        /**
         * Whether it's asked things elsewhere too, by its own means, as by Claude's
         * Remote Control. It tells us of them, but not of when it's done.
         */
        this.shared = false;
        /** Counts the conversations that have been shown. */
        this.shown = 0;
        this.lastId = 0;
        /** @type {Map<number, {resolve: (result: any) => void, reject: (e: Error) => void}>} what it hasn't answered yet */
        this.waiting = new Map();
        /** @type {ReturnType<typeof import("./app.js").connect> | null} */
        this.ws = null;
    }

    get ended() {
        return this.state === "ended";
    }

    /** Whether nothing has been asked in it, or shown. */
    get unused() {
        return !this.turns.length && !this.queue.length && !this.id;
    }

    /** What to call the conversation: as the agent does, or by its first question. */
    get called() {
        const first = this.turns[0] ?? this.queue[0];
        return this.title || first?.text.split("\n")[0] || first?.files[0]?.name || "New conversation";
    }

    /** What it waits for the user to allow, or answer, if anything. */
    get asks() {
        for (const turn of this.turns.toReversed()) {
            const did = turn.over ? undefined : turn.parts.find((p) => p.is === "did" && p.answer);
            if (did) return /** @type {Did} */ (did);
        }
    }

    changed() {
        this.dispatchEvent(new Event("change"));
    }

    /** Starts it, or starts it again, in the conversation it was in. */
    connect() {
        this.state = "starting";
        this.problem = "";
        this.shared = false;
        const ws = this.ws = this.reach(this.dir);
        ws.onmessage = (/** @type {MessageEvent} */ e) => ws === this.ws && this.receive(readMessage(e));
        ws.onclose = () => ws === this.ws && this.end("The agent has ended.");
        this.changed();
    }

    /** It's over, for why, unless that's been said. @param {string} [why] */
    end(why = "") {
        if (this.ended) return;
        this.finish();
        this.state = "ended";
        this.problem = why;
        for (const {reject} of this.waiting.values()) reject(new Error(why));
        this.waiting.clear();
        this.ws?.close();
        this.ws = null;
        this.changed();
    }

    /** Starts it in another folder, before anything's asked. @param {string} dir */
    goTo(dir) {
        this.end();
        this.dir = dir;
        this.recent = [];
        this.connect();
    }

    /**
     * @param {any} message of the agent's, JSON-RPC; or the console's own, which
     *     has a type: of the host, as a session's client has them too (protocol.d.ts),
     *     or what became of the agent
     */
    receive(message) {
        const {type, id, method, params, result, error} = message;
        if (type) switch (type) {
            case "host":
                this.home = message.home ?? "";
                this.host = message.name ?? "";
                this.about = message;
                return;
            case "agent":
                this.dir = message.dir;
                return this.attempt(this.start());
            case "error": return this.end(message.message);
            default: return;
        }
        if (method && id !== undefined) this.asked(id, method, params);
        else if (method === "session/update") {
            // What it takes, it may say before we're told the conversation's id.
            if (params.sessionId === this.sessionId || !this.sessionId && params.update.sessionUpdate === "available_commands_update") this.update(params.update);
        } else if (method === "$/cancel_request") this.withdrawn(params.requestId);
        else if (!method) {
            const asked = this.waiting.get(id);
            this.waiting.delete(id);
            if (error) asked?.reject(new AgentError(error));
            else asked?.resolve(result);
        }
    }

    /** @param {object} message */
    send(message) {
        if (this.ws?.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify({jsonrpc: "2.0", ...message}));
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

    /** Ends it, with why, if something it can't do without fails; unless it has been started again since. @param {Promise<void>} what */
    attempt(what) {
        const {ws} = this;
        what.catch((e) => ws === this.ws && this.end(whyNot(e)));
    }

    async start() {
        const {protocolVersion, agentInfo, agentCapabilities: can} = await this.request("initialize", {
            protocolVersion: VERSION,
            // Commands' output, as text with how they exited: an extension that Claude's and others' have.
            clientCapabilities: {elicitation: {form: {}, url: {}}, _meta: {terminal_output: true, terminal_output_delta: true}},
            clientInfo: {name: "raggedy-console", title: "Raggedy Console", version: "0"},
        });
        if (protocolVersion !== VERSION) throw new Error(`The agent speaks version ${protocolVersion} of its protocol, and the console ${VERSION}.`);
        this.name = (agentInfo?.title || agentInfo?.name || this.name).replace(/ Agent$/, "");
        const session = can?.sessionCapabilities, prompt = can?.promptCapabilities;
        this.can = {
            list: Boolean(session?.list && can?.loadSession), load: Boolean(can?.loadSession),
            see: Boolean(prompt?.image), embed: Boolean(prompt?.embeddedContext),
        };
        if (this.id && this.can.load) await this.load(this.id);
        else {
            this.id = "";
            await this.begin();
        }
    }

    /** Begins a new conversation, and says what others there have been. */
    async begin() {
        const shown = this.clear();
        this.chosen.clear();
        this.list();
        const {sessionId, ...can} = await this.request("session/new", {cwd: this.dir, mcpServers: []});
        if (shown !== this.shown) return; // the user has opened another since
        this.sessionId = sessionId;
        this.settings = settingsOf(can);
        this.ready();
    }

    /** Leaves the conversation, for another. */
    fresh() {
        this.stop();
        this.id = "";
        if (this.ended) return this.connect();
        this.attempt(this.begin());
    }

    /** For another conversation to be shown: which is, of all there have been. */
    clear() {
        this.state = "starting";
        this.replaying = false;
        this.turns = [];
        this.touched.clear();
        this.commands = [];
        this.title = "";
        this.asOf = "";
        this.sessionId = "";
        this.changed();
        return ++this.shown;
    }

    async list() {
        if (!this.can.list) return;
        const list = async (/** @type {object} */ params) => /** @type {Past[]} */ ((await this.request("session/list", params)).sessions);
        const {dir} = this;
        try {
            const recent = await list({cwd: dir});
            if (dir !== this.dir) return;
            this.recent = recent;
            this.changed();
            this.dirs = [...new Set((await list({})).map((s) => s.cwd))];
        } catch (e) {
            if (!this.ended && dir === this.dir) console.warn("the agent's conversations:", e); // the user can still begin one
        }
    }

    /** Shows a conversation there has been, to go on with. @param {Past} past */
    open(past) {
        this.clear();
        this.title = past.title ?? "";
        this.attempt(this.load(past.sessionId));
    }

    /** @param {string} id */
    async load(id) {
        const {title} = this;
        if (id !== this.id) this.chosen.clear();
        const shown = this.clear();
        Object.assign(this, {title, id, sessionId: id, replaying: true});
        const can = await this.request("session/load", {sessionId: id, cwd: this.dir, mcpServers: []}) ?? {};
        if (shown !== this.shown) return;
        this.settings = settingsOf(can);
        this.replaying = false;
        for (const turn of this.turns) this.over(turn);
        // Again, it's to do as it did.
        for (const [setting, value] of this.chosen) this.set(setting, value);
        this.mark();
        this.ready();
    }

    /** When the conversation last changed, as the agent says; "" if it doesn't. */
    async changedAt() {
        if (!this.can.list || !this.id) return "";
        const {sessionId, dir} = this;
        const {sessions} = await this.request("session/list", {cwd: dir});
        return /** @type {Past[]} */ (sessions).find((s) => s.sessionId === sessionId)?.updatedAt ?? "";
    }

    /** What's shown is all there is of the conversation. */
    async mark() {
        const {shown} = this;
        const at = await this.changedAt().catch(() => "");
        if (shown === this.shown) this.asOf = at;
    }

    /**
     * Has the conversation be as it's kept, before it's gone on with: another
     * program, such as Claude Code in a terminal, may have since. The agent
     * itself reads it only as it starts, so it's started again; but not if it's
     * shared, as what's new may well have come by it, and that would end the sharing.
     */
    async catchUp() {
        if (this.state !== "ready" || this.checking) return;
        const {shown, asOf} = this;
        if (asOf && !this.shared) {
            this.checking = true;
            const at = await this.changedAt().catch(() => "");
            this.checking = false;
            if (shown !== this.shown || this.state !== "ready") return;
            if (at && at !== asOf) {
                this.end();
                return this.connect();
            }
        }
        if (this.queue.length) this.ready();
    }

    /** It can be asked something: what's waiting to be, if anything is. */
    ready() {
        this.state = "ready";
        const next = this.queue.shift();
        if (next) this.turn(next);
        else this.changed();
    }

    /**
     * Asks a question, once it's ready for one. If it waits for an answer of
     * the user's, it's told this instead.
     * @param {string} text
     * @param {import("./agent-files.js").Attachment[]} [files]
     */
    ask(text, files = []) {
        const question = {text, files};
        if (this.asks) {
            this.queue.unshift(question);
            this.cancel();
        } else this.queue.push(question);
        if (this.ended) this.connect();
        this.changed();
        this.catchUp();
    }

    /** Takes back what's still to be asked. @param {Question} question */
    unask(question) {
        this.queue = this.queue.filter((q) => q !== question);
        this.changed();
    }

    /** @param {Question} question */
    async turn(question) {
        this.finish(); // one asked elsewhere
        const {shown} = this;
        /** @type {Turn} */
        const turn = {...question, parts: [], over: false, began: Date.now(), version: 0};
        this.turns.push(turn);
        this.state = "working";
        this.changed();
        try {
            this.id = this.sessionId;
            const {text, files} = question;
            const {stopReason} = await this.request("session/prompt", {
                sessionId: this.sessionId, prompt: [...files.map((f) => blockOf(f, this.can.embed)), ...text ? [{type: "text", text}] : []],
            });
            const why = STOPPED[stopReason];
            if (why) this.note(turn, why);
        } catch (e) {
            if (this.ended) return;
            if (e instanceof AgentError && e.held && this.turns.at(-1) === turn) { // the agent has let go of it
                this.turns.pop();
                this.queue.unshift(question);
                return this.end(whyNot(e));
            }
            this.note(turn, whyNot(e));
        }
        if (shown !== this.shown) return; // it was left for another conversation
        this.finish(turn);
        this.mark();
        this.ready();
    }

    /** A turn is over, or all that were going on. @param {Turn[]} turns */
    finish(...turns) {
        for (const turn of turns.length ? turns : this.turns) {
            if (turn.over) continue;
            turn.ended = Date.now();
            this.over(turn);
        }
    }

    /** @param {Turn} turn */
    over(turn) {
        for (const p of turn.parts) if (p.is === "did") p.answer?.();
        turn.over = true;
        turn.version++;
    }

    /** @param {Turn} turn @param {string} text */
    note(turn, text) {
        turn.parts.push({is: "note", text});
        turn.version++;
    }

    /**
     * Stops what it's doing, for the user to say what next.
     * @returns {Question[]} what was still to be asked
     */
    stop() {
        const {queue} = this;
        this.queue = [];
        this.cancel();
        this.changed();
        return queue;
    }

    cancel() {
        if (this.state !== "working" && !this.asks) return;
        this.send({method: "session/cancel", params: {sessionId: this.sessionId}});
        for (const {parts, over} of this.turns) if (!over) for (const p of parts) if (p.is === "did") p.answer?.();
    }

    /** The user has it work another way. @param {string} id a setting's @param {string} value */
    async set(id, value) {
        const {settings: was, sessionId} = this;
        const setting = was.find((s) => s.id === id);
        if (!setting?.choices.some((c) => c.value === value)) return;
        this.chosen.set(id, value);
        if (setting.value === value) return;
        this.settings = was.map((s) => s === setting ? {...s, value} : s);
        this.changed();
        try {
            const result = await (id ? this.request("session/set_config_option", {sessionId, configId: id, value})
                : this.request("session/set_mode", {sessionId, modeId: value}));
            // Another may have changed with it, as the effort does with the model.
            if (sessionId === this.sessionId && result?.configOptions) this.settings = settingsOf(result);
        } catch (e) {
            console.warn(`the agent's ${setting.name}:`, e);
            this.chosen.delete(id);
            this.settings = this.settings.map((s) => s.id === id ? setting : s);
        }
        this.changed();
    }

    /** It works another way by itself, as once a plan of its own is agreed to. @param {Setting[]} settings */
    works(settings) {
        this.settings = settings;
        for (const {id, value} of settings) if (this.chosen.has(id)) this.chosen.set(id, value);
    }

    /** It asks something of us. @param {string | number} id @param {string} method @param {any} params */
    asked(id, method, params) {
        const allow = method === "session/request_permission";
        if (!allow && method !== "elicitation/create") return this.send({id, error: {code: -32601, message: `the console has no ${method}`}});
        /** @param {any} answer */
        const reply = (answer) => this.send({id, result: allow
            ? {outcome: answer === undefined ? {outcome: "cancelled"} : {outcome: "selected", optionId: answer}}
            : answer === undefined ? {action: "cancel"} : answer ? {action: "accept", ...params.mode === "form" ? {content: answer} : {}} : {action: "decline"}});
        if (params.sessionId !== this.sessionId || !["ready", "working"].includes(this.state) || !allow && !["form", "url"].includes(params.mode)) return reply(undefined);
        // A form may be of something it has said it does, or come by itself.
        const toolCallId = params.toolCallId ?? `form-${id}`;
        const {turn, did} = this.did(allow ? params.toolCall : this.find(toolCallId) ? {toolCallId} : {toolCallId, title: params.message});
        did.answer?.(); // to what it asked of the same before
        did.asked = id;
        if (allow) did.options = params.options;
        else if (params.mode === "url") did.page = {message: params.message, url: params.url};
        else did.form = formOf(params);
        did.answer = (answer) => {
            did.options = did.form = did.page = did.answer = undefined;
            if (did.began) did.began = Date.now(); // it hasn't, until now
            if (!allow) did.answered = answer && typeof answer === "object" ? Object.values(answer).flat().join(", ") : "";
            turn.version++;
            reply(answer);
            this.changed();
        };
        this.changed();
    }

    /** It no longer waits for an answer. @param {string | number} id */
    withdrawn(id) {
        const {asks} = this;
        if (asks?.asked === id) asks.answer?.();
    }

    /**
     * What it says of something it does: what's new of it, if it has before.
     * @param {ToolCall & {_meta?: any}} said
     */
    did({_meta, ...said}) {
        // What it leaves as it was, it may say as null.
        const call = /** @type {ToolCall} */ (Object.fromEntries(Object.entries(said).filter(([, v]) => v !== null)));
        const {turn, did} = this.find(call.toolCallId) ?? this.add(call);
        const over = ["completed", "failed"].includes(call.status ?? "");
        if (over && !this.replaying) did.ended ??= Date.now();
        did.call = {...did.call, ...call};
        for (const {path} of call.locations ?? []) {
            this.touched.delete(path);
            this.touched.add(path);
        }
        if (_meta?.terminal_output) did.output = _meta.terminal_output.data;
        if (_meta?.terminal_output_delta) did.output += _meta.terminal_output_delta.data;
        did.exitCode = _meta?.terminal_exit?.exit_code ?? did.exitCode;
        turn.version++;
        return {turn, did};
    }

    /** Something it has said it does: in the last turn, unless it went on after. @param {string} id */
    find(id) {
        for (const turn of this.turns.toReversed()) {
            for (const p of turn.parts) if (p.is === "did" && p.call.toolCallId === id) return {turn, did: p};
        }
    }

    /** @param {ToolCall} call */
    add(call) {
        /** @type {Did} */
        const did = {is: "did", call, output: "", ...this.replaying ? {} : {began: Date.now()}};
        const turn = this.current();
        turn.parts.push(did);
        return {turn, did};
    }

    /** The turn that what it says is of. */
    current() {
        const last = this.turns.at(-1);
        if (last) return last;
        // It has something to say before it's asked anything.
        /** @type {Turn} */
        const turn = {text: "", files: [], parts: [], over: !this.replaying, version: 0};
        this.turns.push(turn);
        return turn;
    }

    /** @param {any} update */
    update(update) {
        if (this.state === "ready") this.mark(); // that's its own doing, such as a title
        switch (update.sessionUpdate) {
            case "agent_message_chunk":
            case "agent_thought_chunk": {
                const turn = this.current(), {parts} = turn;
                const {content, messageId: message = undefined} = update;
                const is = update.sessionUpdate === "agent_message_chunk" ? "said" : "thought";
                const picture = is === "said" && pictureOf(content, "Picture");
                if (picture) parts.push({is: "drew", picture});
                else if (content.type === "text" && content.text) {
                    const last = parts.at(-1);
                    if (last?.is === is && last.message === (message ?? undefined)) last.text += content.text;
                    else parts.push({is, text: content.text, message: message ?? undefined});
                }
                turn.version++;
                break;
            }
            case "user_message_chunk": {
                const part = partOf(update.content);
                if (!this.replaying) {
                    // Some say again what we ask.
                    const asked = this.turns.at(-1);
                    if (this.state === "working" && asked?.began && !asked.message && (!part || "file" in part || asked.text.includes(part.text))) return;
                    this.shared = true;
                }
                this.wasAsked(part, update.messageId ?? undefined);
                break;
            }
            case "tool_call":
            case "tool_call_update":
                this.did(update);
                break;
            case "plan": {
                const turn = this.current();
                turn.plan = update.entries;
                turn.version++;
                break;
            }
            case "current_mode_update":
                this.works(this.settings.map((s) => s.kind === "mode" ? {...s, value: update.currentModeId} : s));
                break;
            case "config_option_update":
                this.works(settingsOf(update));
                break;
            case "available_commands_update":
                this.commands = update.availableCommands.map((/** @type {any} */ c) => ({name: c.name, about: c.description ?? "", hint: c.input?.hint ?? ""}));
                break;
            case "session_info_update":
                this.title = update.title ?? this.title;
                break;
            default:
                return; // what isn't shown, such as what it has used
        }
        if (!this.replaying) this.changed(); // there can be thousands
    }

    /**
     * A part of a question from before, or elsewhere: of the last, unless there's more after
     * that, or it's another's.
     * @param {ReturnType<typeof partOf>} part @param {string} [message]
     */
    wasAsked(part, message) {
        let turn = this.turns.at(-1);
        if (!turn || turn.over || turn.parts.length || turn.message !== message) {
            // One of ours goes on, and what comes next is of either.
            if (turn && this.state !== "working") this.over(turn);
            turn = {text: "", files: [], message, parts: [], over: false, version: 0, ...this.replaying ? {} : {began: Date.now()}};
            this.turns.push(turn);
        }
        if (part && "file" in part) turn.files.push(part.file);
        else if (part) turn.text += part.text;
        turn.version++;
    }
}

/**
 * What an agent has to choose: its options, or of one that has none, its modes.
 * Which it has, it says as a conversation begins, and all of them as any changes.
 * @param {any} can @returns {Setting[]}
 */
function settingsOf(can) {
    const {configOptions, modes} = can ?? {};
    /** @type {Setting[]} */
    const settings = (configOptions ?? []).filter((/** @type {any} */ o) => o.type === "select").map((/** @type {any} */ o) => ({
        id: o.id, name: o.name, kind: o.category ?? undefined, value: o.currentValue,
        choices: o.options.flatMap((/** @type {any} */ c) => c.options ?? c).map((/** @type {any} */ c) => ({value: c.value, name: c.name, about: c.description ?? undefined})),
    }));
    if (!modes || settings.some((s) => s.kind === "mode")) return settings;
    return [...settings, {id: "", name: "Mode", kind: "mode", value: modes.currentModeId, choices: modes.availableModes.map((/** @type {any} */ m) => ({value: m.id, name: m.name, about: m.description ?? undefined}))}];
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
    if (e instanceof AgentError && e.held) return "Another program has this conversation open. Close it there first, or go on with it there.";
    return e instanceof Error ? e.message : String(e);
}
