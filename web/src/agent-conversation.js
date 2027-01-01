/**
 * A conversation with a coding agent: turns, each what the user asks, and all the
 * agent does about it. It's only what has been said, as the agent's messages
 * have it; asking, and answering, are agent.js's.
 */
import {partOf, pictureOf} from "./agent-files.js";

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
 */

export class Conversation {
    /** @param {() => number} now when what it's being told of was said, in ms */
    constructor(now) {
        this.now = now;
        /** What the agent calls it, if it does. */
        this.title = "";
        /** @type {Turn[]} */
        this.turns = [];
        /** @type {Set<string>} the files it has read or changed, by their paths as it has them, the last last */
        this.touched = new Set();
        /** @type {Map<string | number, {turn: Turn, did: Did}>} what waits for an answer of the user's, by what it calls its asking */
        this.waits = new Map();
        /** How full its memory is, from 0 to 1, and in words, if the agent says. */
        this.context = {full: 0, about: ""};
        /** Whether what's told is of before. */
        this.replaying = false;
    }

    /** What it waits for the user to allow, or answer, if anything. */
    get asks() {
        for (const turn of this.turns.toReversed()) {
            const did = turn.over ? undefined : turn.parts.find((p) => p.is === "did" && p.answer);
            if (did) return /** @type {Did} */ (did);
        }
    }

    /** The user asks something: what was going on is over. @param {Question} question @returns {Turn} */
    begin(question) {
        this.finish();
        /** @type {Turn} */
        const turn = {...question, parts: [], over: false, began: this.now(), version: 0};
        this.turns.push(turn);
        return turn;
    }

    /** All there was before has been told. */
    replayed() {
        this.replaying = false;
        for (const turn of this.turns) this.over(turn);
    }

    /** A turn is over, or all that were going on. @param {Turn[]} turns */
    finish(...turns) {
        for (const turn of turns.length ? turns : this.turns) {
            if (turn.over) continue;
            turn.ended = this.now();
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
     * Something the agent does waits for the user.
     * @param {string | number} id what it calls its asking
     * @param {ToolCall} call
     * @param {Pick<Did, "options" | "form" | "page" | "answer">} needs
     */
    wait(id, call, needs) {
        const {turn, did} = this.did(call);
        did.answer?.(); // to what it asked of the same before
        Object.assign(did, needs);
        this.waits.set(id, {turn, did});
    }

    /** Calls off all that waits for the user. */
    callOff() {
        for (const {did} of this.waits.values()) did.answer?.();
    }

    /** It has its answer, by anyone; or no longer waits for one. @param {string | number} id @param {any} [result] */
    answered(id, result) {
        const {turn, did} = this.waits.get(id) ?? {};
        if (!turn || !did) return;
        this.waits.delete(id);
        if ([...this.waits.values()].some((w) => w.did === did)) return; // it has asked something else of the same since
        did.options = did.form = did.page = did.answer = undefined;
        if (did.began) did.began = this.now(); // it hasn't, until now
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
        if (over && !this.replaying) did.ended ??= this.now();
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
        const did = {is: "did", call, output: "", ...this.replaying ? {} : {began: this.now()}};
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

    /** What's new, as the agent says. @param {any} update */
    update(update) {
        switch (update.sessionUpdate) {
            case "usage_update": {
                const {used, size} = update, count = (/** @type {number} */ n) => n.toLocaleString("en", {notation: "compact"});
                if (size > 0) this.context = {full: used / size, about: `${count(used)} of ${count(size)} tokens`};
                return;
            }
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
            case "session_info_update":
                this.title = update.title ?? this.title;
                break;
            // What it has used, and other such, isn't shown.
        }
    }

    /** Whether a part of a question only says again what was last asked, as some do. @param {ReturnType<typeof partOf>} part */
    repeats(part) {
        const asked = this.turns.at(-1);
        return Boolean(asked?.began && !asked.message && (!part || "file" in part || asked.text.includes(part.text)));
    }

    /**
     * A part of a question from before, or elsewhere: of the last, unless there's more after
     * that, or it's another's.
     * @param {ReturnType<typeof partOf>} part @param {string | undefined} message its ID
     * @param {boolean} working whether it's at one of ours
     */
    wasAsked(part, message, working) {
        let turn = this.turns.at(-1);
        if (!turn || turn.over || turn.parts.length || turn.message !== message) {
            // One of ours goes on, and what comes next is of either.
            if (turn && !working) this.over(turn);
            turn = {text: "", files: [], message, parts: [], over: false, version: 0, ...this.replaying ? {} : {began: this.now()}};
            this.turns.push(turn);
        }
        if (part && "file" in part) turn.files.push(part.file);
        else if (part) turn.text += part.text;
        turn.version++;
    }
}
