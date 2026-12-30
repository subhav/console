/**
 * A coding agent on the shell's host, and a conversation with it, over the
 * Agent Client Protocol (https://agentclientprotocol.com): JSON-RPC, a message
 * each way at a time. The agent is a session of its own there
 * (cmd/console/server/agent.go), which others may be at too, or may have been: so
 * all that's shown is by what was said, in its order, whoever said it. What we
 * say ourselves counts once we're told of it, as all are; and what to say next
 * is by how things then are (next).
 *
 * What's here is the client's side of what we use of the protocol: the
 * conversations there have been, asking, what the agent says and does, and what
 * it needs allowed. It's given no files or terminals of ours: it has the host's own.
 *
 * A conversation is turns: what the user asks, and all the agent does about it.
 */
import {blockOf, partOf, pictureOf} from "./agent-files.js";
import {formOf} from "./agent-form.js";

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

/**
 * @typedef {object} Asked what the agent was asked, and hasn't answered yet
 * @property {string} method
 * @property {any} params
 * @property {boolean} [ours] whether it was by us
 * @property {Question} [question] for a turn of ours
 * @property {Turn} [turn] that it began
 * @property {Setting} [was] what it's to change, as that was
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

/** Says "change" as anything of it does, and "left" once it's been detached from. */
export class Agent extends EventTarget {
    /**
     * @param {(agent: Agent) => import("./connection.js").Connection} reach a connection to its session, or to one that starts in its folder
     * @param {string} dir that folder; "" for the usual one
     * @param {string} [id] a conversation of ours to go on with; or it's a new one
     * @param {string} [session] the session it's in, if there is one
     */
    constructor(reach, dir, id = "", session = "") {
        super();
        this.reach = reach;
        this.dir = dir;
        this.session = session;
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
        /** Whether the conversations there have been were asked for. */
        this.listed = false;
        /** Whether it's telling us of what was before. */
        this.replaying = false;
        /**
         * Whether it's asked things elsewhere too, by its own means, as by Claude's
         * Remote Control. It tells us of them, but not of when it's done.
         */
        this.shared = false;
        /** Whether it has been told how we'd talk. */
        this.greeted = false;
        /** The request that the conversation is opened by, or begun. */
        this.opening = "";
        /** @type {Map<string, Asked>} what we've asked, but aren't told of yet, by the requests' ids */
        this.sent = new Map();
        /** @type {Map<string, Asked>} what anyone has */
        this.asked = new Map();
        /** @type {Map<string, {resolve: (result: any) => void, reject: (e: Error) => void}>} what's asked for ourselves alone: see aside */
        this.asides = new Map();
        /** @type {Map<string | number, {turn: Turn, did: Did}>} what waits for an answer of the user's, by what it calls its asking */
        this.waits = new Map();
        /** @type {Map<string | number, object>} what it asks that can't be done, and how it's to be told so */
        this.refused = new Map();
        /** What our requests' ids start with: no other client's do. */
        this.us = Math.random().toString(36).slice(2, 10);
        this.lastId = 0;
        /** @type {import("./connection.js").Connection | null} */
        this.conn = null;
        /** Whether we've been told all that's been said: before, there's nothing for us to say. */
        this.live = false;
        /** Whether its session has answered, ever; and whether it does now, or is being reached again. */
        this.there = false;
        this.away = false;
        /** Whether we're leaving it to go on without us. */
        this.leaving = false;
        /** How much of what was said we've heard. */
        this.heard = 0;
        /** How far our clock is ahead of its host's, in ms; and when what's being heard was said, by ours. */
        this.ahead = 0;
        this.at = 0;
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

    /** Goes to its session; or starts it, or starts it again, in the conversation it was in. */
    connect() {
        this.state = "starting";
        this.problem = "";
        this.shared = this.greeted = this.there = this.away = this.live = this.listed = this.checking = false;
        this.heard = 0;
        this.opening = this.sessionId = "";
        for (const map of [this.sent, this.asked, this.waits, this.refused]) map.clear();
        const conn = this.conn = this.reach(this);
        conn.addEventListener("update", (e) => conn === this.conn && this.receive(/** @type {CustomEvent} */ (e).detail));
        conn.addEventListener("close", () => conn === this.conn && this.lost());
        conn.connect();
        this.changed();
    }

    /** It can't be reached, for now: it goes on, and is told of as it's reached again. */
    lost() {
        this.live = false;
        this.away = this.there;
        this.forget("The connection was lost.");
        this.changed();
    }

    /** What we've asked for ourselves won't be answered, nor what hasn't got there. @param {string} why */
    forget(why) {
        for (const {reject} of this.asides.values()) reject(new Error(why));
        this.asides.clear();
        this.sent.clear();
    }

    /** It's over, for why, unless that's been said; and so is its session. @param {string} [why] */
    end(why = "") {
        if (this.ended) return;
        this.at = Date.now();
        this.finish();
        this.waits.clear();
        this.state = "ended";
        this.problem = why;
        const {conn} = this;
        this.conn = null;
        this.session = "";
        this.live = this.away = false;
        this.forget(why);
        conn?.send(/** @type {any} */ ({type: "kill"}));
        conn?.leave();
        this.changed();
    }

    /** Leaves it, as its tab closes: it ends soon, unless it's come back to. */
    leave() {
        const {conn} = this;
        this.conn = null;
        this.live = false;
        this.forget("");
        conn?.leave();
    }

    /** Leaves it to go on by itself. */
    detach() {
        this.leaving = true;
        this.conn?.send(/** @type {any} */ ({type: "detach"}));
    }

    /** Goes to a session there is, in place of this one, which nothing has been asked in. @param {string} session */
    join(session) {
        this.end();
        this.session = session;
        this.connect();
    }

    /** Starts it in another folder, before anything's asked. @param {string} dir */
    goTo(dir) {
        this.end();
        this.dir = dir;
        this.recent = [];
        this.connect();
    }

    /**
     * @param {any} message what its session tells us: of the host, as a shell's
     *     does (protocol.d.ts); where it is ("agent"); what has been said, a message at a
     *     time ("said"), and that that's all ("live"); or what became of it
     */
    receive(message) {
        switch (message.type) {
            case "host":
                this.home = message.home ?? "";
                this.host = message.name ?? "";
                this.about = message;
                return;
            case "agent":
                this.session = message.session;
                this.dir = message.dir;
                this.ahead = Date.now() - message.now;
                this.there = true;
                this.away = false;
                return;
            case "said":
                return this.said(message);
            case "live":
                this.live = true;
                if (!this.asked.has(this.opening)) this.opening = ""; // it didn't get there
                if (this.state === "ready") this.mark();
                this.next();
                return this.changed();
            case "error":
                if (this.away) return; // we go on trying
                return this.end(message.message);
            case "gone":
                if (this.leaving) return void this.dispatchEvent(new Event("left"));
                if (this.there) return this.end("The agent has ended.");
                // It has since we were last here: there's still the conversation.
                this.end();
                return this.connect();
        }
    }

    /**
     * Something was said, to the agent or by it.
     * @param {{n?: number, from: "client" | "agent", at: number, message: any}} said the
     *     nth thing; or it's an answer to what someone asked for themselves
     */
    said({n = 0, from, at, message}) {
        if (n && n <= this.heard) return; // before we lost it
        this.heard = Math.max(n, this.heard);
        this.at = at + this.ahead;
        if (from === "client") this.told(message);
        else this.hears(message);
        if (!this.live) return;
        this.next();
        if (!this.replaying) this.changed(); // there can be thousands
    }

    /** What it was told, by us or another client. @param {any} message JSON-RPC, as in hears */
    told({id, method, params, result}) {
        if (!method) return this.answered(id, result);
        /** @type {Asked} */
        const asked = this.sent.get(id) ?? {method, params};
        this.sent.delete(id);
        if (id !== undefined) this.asked.set(id, asked);
        switch (method) {
            case "session/new":
                this.clear();
                this.id = "";
                this.opening = id;
                break;
            case "session/load":
                if (!asked.ours) this.chosen.clear();
                this.clear();
                this.title = params._meta?.title ?? "";
                this.id = this.sessionId = params.sessionId;
                this.replaying = true;
                this.opening = id;
                break;
            case "session/prompt": {
                const {question = questionOf(params.prompt)} = asked;
                this.queue = this.queue.filter((q) => q !== question);
                this.finish(); // one asked elsewhere
                this.id = this.sessionId;
                asked.turn = {...question, parts: [], over: false, began: this.at, version: 0};
                this.turns.push(asked.turn);
                this.state = "working";
                break;
            }
            case "session/set_mode":
            case "session/set_config_option":
                asked.was ??= this.settings.find((s) => s.id === (params.configId ?? ""));
                this.choose(params.configId ?? "", params.value ?? params.modeId);
        }
    }

    /** What it says. @param {any} message */
    hears({id, method, params, result, error}) {
        if (method && id !== undefined) this.asksUs(id, method, params);
        else if (method === "session/update") {
            // What it takes, it may say before we're told the conversation's id.
            if (params.sessionId === this.sessionId || !this.sessionId && params.update.sessionUpdate === "available_commands_update") this.update(params.update);
        } else if (method === "$/cancel_request") {
            // Though it's no longer to be answered, it may count on that.
            this.waits.get(params.requestId)?.did.answer?.();
            this.answered(params.requestId);
        } else if (!method) {
            const aside = this.asides.get(id);
            this.asides.delete(id);
            if (error) aside?.reject(new AgentError(error));
            else aside?.resolve(result);
            const asked = this.asked.get(id);
            this.asked.delete(id);
            if (asked) this.settled(id, asked, result ?? {}, error && new AgentError(error));
        }
    }

    /**
     * It has answered what it was asked.
     * @param {string} id @param {Asked} asked @param {any} result @param {AgentError} [error]
     */
    settled(id, {method, ours, question, turn, was}, result, error) {
        switch (method) {
            case "initialize":
                if (error) return this.fail(error);
                return this.greets(result);
            case "session/new":
            case "session/load":
                if (id !== this.opening) return; // the user has opened another since
                this.opening = "";
                if (error) return this.fail(error);
                this.sessionId ||= result.sessionId;
                this.settings = settingsOf(result);
                this.replaying = false;
                for (const turn of this.turns) this.over(turn);
                this.state = "ready";
                if (method === "session/new") return;
                this.mark();
                // Again, it's to do as it did.
                if (ours) for (const [setting, value] of this.chosen) this.set(setting, value);
                return;
            case "session/prompt": {
                if (!turn || !this.turns.includes(turn)) return; // it was left for another conversation
                if (error?.held && this.turns.at(-1) === turn) { // the agent has let go of it
                    this.turns.pop();
                    if (question) this.queue.unshift(question);
                    return this.fail(error);
                }
                const why = error ? whyNot(error) : STOPPED[result.stopReason];
                if (why) this.note(turn, why);
                this.finish(turn);
                this.state = "ready";
                return this.mark();
            }
            case "session/set_mode":
            case "session/set_config_option":
                if (error && was) {
                    console.warn(`the agent's ${was.name}:`, error);
                    this.chosen.delete(was.id);
                    this.settings = this.settings.map((s) => s.id === was.id ? was : s);
                } else if (result.configOptions) this.settings = settingsOf(result); // another may have changed with it, as the effort does with the model
        }
    }

    /** It can't go on, for what it said; but if that was before we came, it's worth another try. @param {AgentError} error */
    fail(error) {
        if (this.live) this.end(whyNot(error));
    }

    /** What's to be said now, by how things are. */
    next() {
        if (!this.live) return;
        for (const [id, reply] of this.refused) this.send({id, ...reply});
        this.refused.clear();
        const asking = (/** @type {string} */ method) => [...this.sent.values(), ...this.asked.values()].some((a) => a.method === method);
        if (!this.greeted) {
            if (!asking("initialize")) this.request("initialize", {
                protocolVersion: VERSION,
                // Commands' output, as text with how they exited: an extension that Claude's and others' have.
                clientCapabilities: {elicitation: {form: {}, url: {}}, _meta: {terminal_output: true, terminal_output_delta: true}},
                clientInfo: {name: "raggedy-console", title: "Raggedy Console", version: "0"},
            });
            return;
        }
        if (!this.id && !this.listed) this.list();
        if (!this.sessionId && !this.opening) {
            const {id, dir: cwd, title} = this;
            this.opening = id && this.can.load ? this.request("session/load", {sessionId: id, cwd, mcpServers: [], ...title ? {_meta: {title}} : {}})
                : this.request("session/new", {cwd, mcpServers: []});
        }
        const [question] = this.queue;
        if (this.state !== "ready" || !question || this.checking || asking("session/prompt")) return;
        const {text, files} = question;
        this.request("session/prompt", {
            sessionId: this.sessionId, prompt: [...files.map((f) => blockOf(f, this.can.embed)), ...text ? [{type: "text", text}] : []],
        }, {question});
    }

    /** @param {object} message */
    send(message) {
        this.conn?.send(/** @type {any} */ ({jsonrpc: "2.0", ...message}));
    }

    /**
     * Asks something of the agent: what comes of it is by its answer (settled).
     * @param {string} method @param {object} params @param {Partial<Asked>} [more]
     * @returns {string} what it's asked as
     */
    request(method, params, more = {}) {
        const id = `${this.us}-${++this.lastId}`;
        this.sent.set(id, {method, params, ours: true, ...more});
        this.send({id, method, params});
        return id;
    }

    /**
     * Asks it something that isn't of the conversation, and so only for ourselves,
     * by its id, which its session knows it by: it doesn't keep that.
     * @param {string} method @param {object} params
     * @returns {Promise<any>}
     */
    aside(method, params) {
        const id = `~${this.us}-${++this.lastId}`;
        return new Promise((resolve, reject) => {
            if (!this.live) return reject(new Error("The agent can’t be reached."));
            this.asides.set(id, {resolve, reject});
            this.send({id, method, params});
        });
    }

    /** What it says of itself, before anything else. @param {any} about */
    greets({protocolVersion, agentInfo, agentCapabilities: can}) {
        if (protocolVersion !== VERSION) return this.end(`The agent speaks version ${protocolVersion} of its protocol, and the console ${VERSION}.`);
        this.greeted = true;
        this.name = (agentInfo?.title || agentInfo?.name || this.name).replace(/ Agent$/, "");
        const session = can?.sessionCapabilities, prompt = can?.promptCapabilities;
        this.can = {
            list: Boolean(session?.list && can?.loadSession), load: Boolean(can?.loadSession),
            see: Boolean(prompt?.image), embed: Boolean(prompt?.embeddedContext),
        };
    }

    /** Leaves the conversation, for another. */
    fresh() {
        this.stop();
        this.id = "";
        this.chosen.clear();
        if (this.ended) return this.connect();
        this.clear();
        this.next();
        this.changed();
    }

    /** For another conversation to be shown. */
    clear() {
        this.state = "starting";
        this.replaying = false;
        this.turns = [];
        this.waits.clear();
        this.touched.clear();
        this.commands = [];
        this.title = "";
        this.asOf = "";
        this.sessionId = "";
        this.opening = "";
        this.listed = false;
    }

    async list() {
        this.listed = true;
        if (!this.can.list) return;
        const list = async (/** @type {object} */ params) => /** @type {Past[]} */ ((await this.aside("session/list", params)).sessions);
        const {dir, conn} = this;
        try {
            const recent = await list({cwd: dir});
            if (dir !== this.dir) return;
            this.recent = recent;
            this.changed();
            this.dirs = [...new Set((await list({})).map((s) => s.cwd))];
        } catch (e) {
            if (this.live && conn === this.conn) console.warn("the agent's conversations:", e); // the user can still begin one
        }
    }

    /** Shows a conversation there has been, to go on with. @param {Past} past */
    open(past) {
        this.clear();
        this.chosen.clear();
        this.id = past.sessionId;
        this.title = past.title ?? "";
        this.next();
        this.changed();
    }

    /** When the conversation last changed, as the agent says; "" if it doesn't. */
    async changedAt() {
        if (!this.can.list || !this.id) return "";
        const {sessionId, dir} = this;
        const {sessions} = await this.aside("session/list", {cwd: dir});
        return /** @type {Past[]} */ (sessions).find((s) => s.sessionId === sessionId)?.updatedAt ?? "";
    }

    /** What's shown is all there is of the conversation. */
    async mark() {
        if (!this.live) return;
        const {sessionId} = this;
        const at = await this.changedAt().catch(() => "");
        if (sessionId === this.sessionId) this.asOf = at;
    }

    /**
     * Has the conversation be as it's kept, before it's gone on with: another
     * program, such as Claude Code in a terminal, may have since. The agent
     * itself reads it only as it starts, so it's started again; but not if it's
     * shared, as what's new may well have come by it, and that would end the sharing.
     */
    async catchUp() {
        if (this.state !== "ready" || this.checking || !this.live) return;
        const {sessionId, asOf} = this;
        if (asOf && !this.shared) {
            this.checking = true;
            const at = await this.changedAt().catch(() => "");
            this.checking = false;
            if (sessionId !== this.sessionId || this.state !== "ready") return;
            if (at && at !== asOf) {
                this.end();
                return this.connect();
            }
        }
        this.next();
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
            this.cancel();
            this.queue.unshift(question);
        } else this.queue.push(question);
        if (this.ended) this.connect();
        this.catchUp();
        this.changed();
    }

    /** Takes back what's still to be asked. @param {Question} question */
    unask(question) {
        this.queue = this.queue.filter((q) => q !== question);
        this.changed();
    }

    /** A turn is over, or all that were going on. @param {Turn[]} turns */
    finish(...turns) {
        for (const turn of turns.length ? turns : this.turns) {
            if (turn.over) continue;
            turn.ended = this.at;
            this.over(turn);
        }
    }

    /** @param {Turn} turn */
    over(turn) {
        for (const [id, {turn: of, did}] of this.waits) {
            if (of !== turn) continue;
            did.answer?.();
            this.answered(id);
        }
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
        // One it has been asked, but we haven't been told so, is stopped too.
        const asked = [...this.sent.values()].map((a) => a.question);
        const queue = this.queue.filter((q) => !asked.includes(q));
        this.queue = [];
        this.cancel();
        this.changed();
        return queue;
    }

    cancel() {
        const asking = [...this.sent.values()].some((a) => a.question);
        if (this.state !== "working" && !this.asks && !asking) return;
        this.send({method: "session/cancel", params: {sessionId: this.sessionId}});
        for (const {did} of this.waits.values()) did.answer?.();
    }

    /** The user has it work another way. @param {string} id a setting's @param {string} value */
    set(id, value) {
        const {sessionId} = this;
        const was = this.settings.find((s) => s.id === id);
        if (!was?.choices.some((c) => c.value === value)) return;
        this.choose(id, value); // already, as that's what it says where it was chosen
        if (was.value === value) return;
        if (id) this.request("session/set_config_option", {sessionId, configId: id, value}, {was});
        else this.request("session/set_mode", {sessionId, modeId: value}, {was});
        this.changed();
    }

    /** @param {string} id @param {string} value */
    choose(id, value) {
        this.chosen.set(id, value);
        this.settings = this.settings.map((s) => s.id === id ? {...s, value} : s);
    }

    /** It works another way by itself, as once a plan of its own is agreed to. @param {Setting[]} settings */
    works(settings) {
        this.settings = settings;
        for (const {id, value} of settings) if (this.chosen.has(id)) this.chosen.set(id, value);
    }

    /** It asks something of us. @param {string | number} id @param {string} method @param {any} params */
    asksUs(id, method, params) {
        const allow = method === "session/request_permission";
        if (!allow && method !== "elicitation/create") return void this.refused.set(id, {error: {code: -32601, message: `the console has no ${method}`}});
        if (params.sessionId !== this.sessionId || this.replaying || !allow && !["form", "url"].includes(params.mode)) return void this.refused.set(id, {result: allow ? {outcome: {outcome: "cancelled"}} : {action: "cancel"}});
        // A form may be of something it has said it does, or come by itself.
        const toolCallId = params.toolCallId ?? `form-${id}`;
        const {turn, did} = this.did(allow ? params.toolCall : this.find(toolCallId) ? {toolCallId} : {toolCallId, title: params.message});
        did.answer?.(); // to what it asked of the same before
        if (allow) did.options = params.options;
        else if (params.mode === "url") did.page = {message: params.message, url: params.url};
        else did.form = formOf(params);
        did.answer = (answer) => this.send({id, result: allow
            ? {outcome: answer === undefined ? {outcome: "cancelled"} : {outcome: "selected", optionId: answer}}
            : answer === undefined ? {action: "cancel"} : answer ? {action: "accept", ...params.mode === "form" ? {content: answer} : {}} : {action: "decline"}});
        this.waits.set(id, {turn, did});
    }

    /** It has its answer, by anyone; or no longer waits for one. @param {string | number} id @param {any} [result] */
    answered(id, result) {
        this.refused.delete(id);
        const {turn, did} = this.waits.get(id) ?? {};
        if (!turn || !did) return;
        this.waits.delete(id);
        if ([...this.waits.values()].some((w) => w.did === did)) return; // it has asked something else of the same since
        did.options = did.form = did.page = did.answer = undefined;
        if (did.began) did.began = this.at; // it hasn't, until now
        if (result?.action) did.answered = Object.values(result.content ?? {}).flat().join(", ");
        turn.version++;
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
        if (over && !this.replaying) did.ended ??= this.at;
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
        const did = {is: "did", call, output: "", ...this.replaying ? {} : {began: this.at}};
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
            // What it has used, and other such, isn't shown.
        }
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
            turn = {text: "", files: [], message, parts: [], over: false, version: 0, ...this.replaying ? {} : {began: this.at}};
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

/** What was asked, by what the agent was sent. @param {import("./agent-files.js").Content[]} prompt @returns {Question} */
function questionOf(prompt) {
    const parts = prompt.map(partOf);
    return {text: parts.map((p) => p && "text" in p ? p.text : "").join(""), files: parts.flatMap((p) => p && "file" in p ? [p.file] : [])};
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
