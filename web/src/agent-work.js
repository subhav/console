/**
 * What an agent does for a question (a Turn, agent.js), as it's shown: what it
 * says of it in full, and what it did folded, to a line that says how much
 * there was.
 *
 * @typedef {import("./agent-conversation.js").Did} Did
 * @typedef {import("./agent-conversation.js").Part} Part
 * @typedef {import("./agent-conversation.js").Turn} Turn
 *
 * @typedef {Part | {is: "folded", parts: Part[]}} Shown
 * @typedef {{path: string, changes: import("./diff.js").DiffLine[][], added: number, removed: number}} Edited a file, with its changes in order
 */
import {pictureOf} from "./agent-files.js";
import {diffLines} from "./diff.js";

/**
 * A turn's parts, in order. Once it's over, that's the answer, after all it
 * did for it. As it works, it's the last it said, what it has done since, and
 * what it waits for the user to say.
 * @param {Turn} turn
 * @returns {Shown[]}
 */
export function outline({parts, over}) {
    if (over) {
        const answer = parts.findLastIndex((p) => p.is === "did" || p.is === "thought") + 1;
        return [...folded(parts.slice(0, answer)), ...parts.slice(answer)];
    }
    const said = parts.findLastIndex((p) => p.is === "said");
    const since = parts.slice(said + 1);
    const asks = (/** @type {Part} */ p) => p.is === "did" && Boolean(p.answer);
    return [
        ...folded(parts.slice(0, Math.max(0, said))),
        ...said < 0 ? [] : [parts[said]],
        ...folded(since.filter((p) => !asks(p))),
        ...since.filter(asks),
    ];
}

/** @param {Part[]} parts @returns {Shown[]} */
const folded = (parts) => parts.length ? [{is: "folded", parts}] : [];

/** What it's doing, in a line: the step of its plan, or else the last thing it began. @param {Turn} turn */
export function doing({plan = [], parts}) {
    const step = plan.findIndex((s) => s.status === "in_progress");
    if (step >= 0) return `Step ${step + 1} of ${plan.length}: ${plan[step].content}`;
    if (parts.at(-1)?.is === "thought") return "Thinking…";
    const last = parts.findLast((p) => p.is === "did");
    if (!last || last.call.status === "completed" || last.call.status === "failed") return "Working…";
    return commandOf(last) || last.call.title || "Working…";
}

/** The files it changed: only as its own tools say, not by what it ran. @param {Turn} turn @returns {Edited[]} */
export function edited({parts}) {
    /** @type {Map<string, Edited>} */
    const files = new Map();
    for (const p of parts) {
        if (p.is !== "did" || p.call.status !== "completed") continue;
        for (const c of p.call.content ?? []) {
            if (c.type !== "diff") continue;
            const lines = diffLines(c.oldText ?? "", c.newText);
            const file = files.get(c.path) ?? {path: c.path, changes: [], added: 0, removed: 0};
            files.set(c.path, file);
            file.changes.push(lines);
            file.added += lines.filter((l) => l.is === "added").length;
            file.removed += lines.filter((l) => l.is === "removed").length;
        }
    }
    return [...files.values()];
}

/**
 * What was done, in short: "Read 22 files, edited 9, ran 31 commands". That
 * it thought goes without saying, unless that's all it did.
 * @param {Part[]} parts
 */
export function summary(parts) {
    const all = parts.filter((p) => p.is === "did");
    const asked = all.filter((p) => p.answered !== undefined).length;
    const calls = all.filter((p) => p.answered === undefined).map((p) => p.call);
    const of = (/** @type {string[]} */ ...kinds) => calls.filter((c) => kinds.includes(c.kind ?? "other"));
    // A file counts once, however often it's read.
    const files = (/** @type {import("./agent-conversation.js").ToolCall[]} */ calls) => new Set(calls.map((c) => c.locations?.[0]?.path ?? c.title ?? c.toolCallId)).size;
    const read = files(of("read")), edited = files(of("edit", "delete", "move"));
    const some = (/** @type {number} */ n, /** @type {string} */ what) => `${n} ${what}${n === 1 ? "" : "s"}`;
    const [searched, fetched, ran, others] = [of("search"), of("fetch"), of("execute"), of("think", "switch_mode", "other")].map((c) => c.length);
    const text = [
        read && `read ${some(read, "file")}`,
        edited && `edited ${read ? edited : some(edited, "file")}`,
        searched && `searched ${searched === 1 ? "once" : `${searched} times`}`,
        fetched && `fetched ${some(fetched, "page")}`,
        ran && `ran ${some(ran, "command")}`,
        asked && `asked ${some(asked, "question")}`,
        others && `did ${others} other ${others === 1 ? "thing" : "things"}`,
    ].filter(Boolean).join(", ") || (parts.every((p) => p.is === "thought") ? "thought" : "said more");
    return text[0].toUpperCase() + text.slice(1);
}

/** What it runs, or would, if that's a command. @param {Did} did */
export function commandOf({call}) {
    if (call.kind !== "execute") return "";
    const {title = ""} = call, {command} = call.rawInput ?? {};
    // Codex's is what runs it, too, as in bash -lc 'ls'. Its title is without.
    return typeof command === "string" && !(title && /^\S*\b(ba|z)?sh -l?c /.test(command)) ? command : title;
}

/**
 * What it says of what it does, as text: but of a command, that's what came
 * out, which one that has no other way to say it has as a block of code.
 * @param {Did} did
 */
export function textOf({call}) {
    return (call.content ?? []).flatMap((c) => c.type === "content" && c.content.text ? [c.content.text] : []).join("\n\n");
}

/** @type {WeakMap<object, import("./agent-files.js").Picture[]>} by what they came in, as they're large */
const pictures = new WeakMap();

/** The pictures it looked at, or that came of it. @param {Part} part */
export function picturesOf(part) {
    if (part.is === "drew") return [part.picture];
    const {content, locations, title} = part.is === "did" ? part.call : {};
    if (!content) return [];
    const name = locations?.[0]?.path.replace(/.*[/\\]/, "") || title || "Picture";
    const known = pictures.get(content) ?? content.flatMap((c) => c.type === "content" ? pictureOf(c.content, name) ?? [] : []);
    pictures.set(content, known);
    return known;
}

/** What came out of a command. @param {Did} did */
export function outputOf(did) {
    const [, , fenced] = /^(`{3,})\w*\n([\s\S]*?)\n?\1\s*$/.exec(textOf(did)) ?? [];
    // Without colors, or the rest a terminal is told; and a line written over has only its last.
    return (did.output || (fenced ?? "")).replace(/\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|.)/g, "")
        .replace(/\r\n/g, "\n").replace(/[^\n]*\r(?!$)/gm, "").replace(/\n+$/, "");
}
