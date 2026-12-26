/**
 * What an agent does for a question (a Turn, agent.js), as it's shown: what's
 * going on and what it says of it in full, and the rest folded, to a line that
 * says how much there was.
 *
 * @typedef {import("./agent.js").Did} Did
 * @typedef {import("./agent.js").Part} Part
 * @typedef {import("./agent.js").Turn} Turn
 *
 * @typedef {Part | {is: "folded", parts: Part[]}} Shown
 */

/** How many of the last things it did stay unfolded as it works. */
const LAST = 3;

/** Whether what it does is worth seeing in full: a command, a change, or what it asks. @param {Did} did */
function matters({call, options}) {
    return Boolean(options) || ["execute", "edit", "delete", "move"].includes(call.kind ?? "");
}

/**
 * What it reads of the user's own shell by running that, if that's all it runs
 * (Session.reader): one command, or the list of them; by its end at most.
 * @param {Did} did
 * @param {Iterable<string>} readers
 * @returns {{command: string} | {list: true} | null}
 */
export function readOf(did, readers) {
    // What needs allowing is shown as it is, as is what went wrong.
    if (did.options || did.exitCode || did.call.status === "failed") return null;
    const run = commandOf(did);
    const reader = [...readers].find((r) => run.startsWith(r));
    const [all, id] = reader && /^(?:\/(\d+))?(?: 2>&1)?(?: \| (?:head|tail)(?: -n)?(?: -?\d+)?)?$/.exec(run.slice(reader.length)) || [];
    if (all === undefined) return null;
    return id ? {command: /^\$ (.*)/m.exec(outputOf(did))?.[1] ?? `command ${id}`} : {list: true};
}

/**
 * A turn's parts, in order. Once it's over, that's the answer, after all it
 * did for it. As it works, it's the last it said, and what it has done since.
 * @param {Turn} turn
 * @param {Iterable<string>} [readers] of the shells it may read
 * @returns {Shown[]}
 */
export function outline({parts, over}, readers = []) {
    if (over) {
        const answer = parts.findLastIndex((p) => p.is === "did") + 1;
        return [...folded(parts.slice(0, answer)), ...parts.slice(answer)];
    }
    const said = parts.findLastIndex((p) => p.is === "said");
    const since = parts.slice(said + 1);
    const last = new Set(since.filter((p) => p.is === "did" && matters(p) && !readOf(p, readers)).slice(-LAST));
    return [
        ...folded(parts.slice(0, Math.max(0, said))),
        ...said < 0 ? [] : [parts[said]],
        ...folded(since.filter((p) => !last.has(p))),
        ...last,
    ];
}

/** @param {Part[]} parts @returns {Shown[]} */
const folded = (parts) => parts.length ? [{is: "folded", parts}] : [];

/**
 * What was done, in short: "Read 22 files, edited 9, ran 31 commands".
 * @param {Part[]} parts
 * @param {Iterable<string>} [readers] of the shells it may read
 */
export function summary(parts, readers = []) {
    const all = parts.filter((p) => p.is === "did");
    const own = all.filter((p) => !readOf(p, readers));
    const calls = own.map((p) => p.call);
    const of = (/** @type {string[]} */ ...kinds) => calls.filter((c) => kinds.includes(c.kind ?? "other"));
    // A file counts once, however often it's read.
    const files = (/** @type {import("./agent.js").ToolCall[]} */ calls) => new Set(calls.map((c) => c.locations?.[0]?.path ?? c.title ?? c.toolCallId)).size;
    const read = files(of("read")), edited = files(of("edit", "delete", "move"));
    const some = (/** @type {number} */ n, /** @type {string} */ what) => `${n} ${what}${n === 1 ? "" : "s"}`;
    const [searched, fetched, ran, others] = [of("search"), of("fetch"), of("execute"), of("think", "switch_mode", "other")].map((c) => c.length);
    const text = [
        read && `read ${some(read, "file")}`,
        edited && `edited ${read ? edited : some(edited, "file")}`,
        searched && `searched ${searched === 1 ? "once" : `${searched} times`}`,
        own.length < all.length && "looked in your shell",
        fetched && `fetched ${some(fetched, "page")}`,
        ran && `ran ${some(ran, "command")}`,
        others && `did ${others} other ${others === 1 ? "thing" : "things"}`,
    ].filter(Boolean).join(", ") || "said more";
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

/** What came out of a command. @param {Did} did */
export function outputOf(did) {
    const [, , fenced] = /^(`{3,})\w*\n([\s\S]*?)\n?\1\s*$/.exec(textOf(did)) ?? [];
    // Without colors, or the rest a terminal is told; and a line written over has only its last.
    return (did.output || (fenced ?? "")).replace(/\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|.)/g, "")
        .replace(/\r\n/g, "\n").replace(/[^\n]*\r(?!$)/gm, "").replace(/\n+$/, "");
}
