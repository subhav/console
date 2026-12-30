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
 * @property {string | number} [asked] what it calls its asking, of either
 * @property {(answer?: string | import("./agent-form.js").Answers | null) => void} [answer]
 *     with an option, or what was filled in, or null to say no more than that one won't; or none, to call it off
 * @property {string} [answered] what was, in words, to a form
 *
 * @typedef {Said | Did | {is: "note", text: string} | {is: "drew", picture: import("./agent-files.js").Picture}} Part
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
 * @typedef {{currentModeId: string, availableModes: {id: string, name: string, description?: string}[]}} Modes
 *     how much it does without asking, and the like, as it names them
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
        /** @type {Modes | null} */
        this.modes = null;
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
        return /** @type {Did | undefined} */ (this.turns.at(-1)?.parts.find((p) => p.is === "did" && p.answer));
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
            if (params.sessionId === this.sessionId) this.update(params.update);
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
            clientCapabilities: {elicitation: {form: {}}, _meta: {terminal_output: true, terminal_output_delta: true}},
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
        this.list();
        const {sessionId, modes} = await this.request("session/new", {cwd: this.dir, mcpServers: []});
        if (shown !== this.shown) return; // the user has opened another since
        this.sessionId = sessionId;
        this.modes = modes ?? null;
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
        // Again, it's to do as it did.
        const mode = id === this.id ? this.modes?.currentModeId : undefined;
        const shown = this.clear();
        Object.assign(this, {title, id, sessionId: id, replaying: true});
        const {modes} = await this.request("session/load", {sessionId: id, cwd: this.dir, mcpServers: []}) ?? {};
        if (shown !== this.shown) return;
        this.modes = modes ?? null;
        this.replaying = false;
        for (const turn of this.turns) this.over(turn);
        if (mode && this.modes && mode !== this.modes.currentModeId) this.setMode(mode);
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
        const last = this.turns.at(-1);
        if (last && !last.over) this.over(last); // one asked elsewhere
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
        if (this.turns.at(-1) !== turn) return; // it was left for another conversation
        this.finish();
        this.mark();
        this.ready();
    }

    /** The turn that's going on is over. */
    finish() {
        const turn = this.turns.at(-1);
        if (!turn || turn.over) return;
        turn.ended = Date.now();
        this.over(turn);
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
        for (const p of this.turns.at(-1)?.parts ?? []) if (p.is === "did") p.answer?.();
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
            console.warn("the agent's mode:", e);
            this.modes = was;
            this.changed();
        }
    }

    /** It asks something of us. @param {string | number} id @param {string} method @param {any} params */
    asked(id, method, params) {
        const allow = method === "session/request_permission";
        if (!allow && method !== "elicitation/create") return this.send({id, error: {code: -32601, message: `the console has no ${method}`}});
        /** @param {any} answer */
        const reply = (answer) => this.send({id, result: allow
            ? {outcome: answer === undefined ? {outcome: "cancelled"} : {outcome: "selected", optionId: answer}}
            : answer === undefined ? {action: "cancel"} : answer ? {action: "accept", content: answer} : {action: "decline"}});
        if (params.sessionId !== this.sessionId || !["ready", "working"].includes(this.state) || !allow && params.mode !== "form") return reply(undefined);
        // A form may be of something it has said it does, or come by itself.
        const toolCallId = params.toolCallId ?? `form-${id}`;
        const {turn, did} = this.did(allow ? params.toolCall : this.find(toolCallId) ? {toolCallId} : {toolCallId, title: params.message});
        did.answer?.(); // to what it asked of the same before
        did.asked = id;
        if (allow) did.options = params.options;
        else did.form = formOf(params);
        did.answer = (answer) => {
            did.options = did.form = did.answer = undefined;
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
            case "agent_message_chunk": {
                const turn = this.current();
                const picture = pictureOf(update.content, "Picture");
                if (picture) {
                    turn.parts.push({is: "drew", picture});
                    turn.version++;
                }
                if (update.content.type !== "text") break;
                const last = turn.parts.at(-1);
                const message = update.messageId ?? undefined;
                if (last?.is === "said" && last.message === message) last.text += update.content.text;
                else turn.parts.push({is: "said", text: update.content.text, message});
                turn.version++;
                break;
            }
            case "user_message_chunk":
                if (!this.replaying) {
                    if (this.state !== "ready") return; // we know what we've asked
                    this.shared = true;
                }
                this.wasAsked(partOf(update.content), update.messageId ?? undefined);
                break;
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
                if (this.modes) this.modes = {...this.modes, currentModeId: update.currentModeId};
                break;
            case "session_info_update":
                this.title = update.title ?? this.title;
                break;
            default:
                return; // its thoughts and commands, which aren't shown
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
            if (turn) this.over(turn);
            turn = {text: "", files: [], message, parts: [], over: false, version: 0};
            this.turns.push(turn);
        }
        if (part && "file" in part) turn.files.push(part.file);
        else if (part) turn.text += part.text;
        turn.version++;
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
    if (e instanceof AgentError && e.held) return "Another program has this conversation open. Close it there first, or go on with it there.";
    return e instanceof Error ? e.message : String(e);
}
