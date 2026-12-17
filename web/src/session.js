/**
 * The shell session as the client knows it: its commands and their state,
 * the terminal's mode, history, pagers, and the rules for when a running
 * command waits for input. No DOM: the view gives it a way to send to the
 * server and a factory for each command's output, feeds it the server's
 * updates through apply(), and re-renders on its "change" event.
 *
 * @typedef {import("./protocol").Update} Update
 * @typedef {import("./protocol").Request} Request
 * @typedef {import("./protocol").Stream} Stream
 * @typedef {import("./editor.js").Completions} Completions
 */

/** How long a command runs before it shows as running. */
export const SLOW_MS = 200;
/**
 * How long a running command's output and terminal mode must stay still
 * before it counts as waiting for input. A progress loop that writes and
 * reads with a timeout (read -t) keeps changing both, and isn't.
 */
export const QUIET_MS = SLOW_MS;

/**
 * What the session needs of a command's output. The view's OutputView is
 * one; tests use a plain object.
 * @typedef {object} Output
 * @property {(stream: Stream, data: string) => void} append
 * @property {() => void} flush
 * @property {(on: boolean) => void} setFullScreen
 * @property {(on: boolean) => void} setInlinePrompt in front of the input,
 *     the last line, while the command waits for a line
 * @property {() => string} promptText that line, while it's in front
 */

/**
 * @typedef {"open" | "paused" | "reading" | "end" | "closed"} PagerState
 *     the server's states, and "reading": asked for more, not yet paused
 */

/**
 * A command and its output. Mutable: output arrives in many small pieces,
 * and the output updates itself, so the view only re-renders the list on
 * "change".
 * @template {Output} [O=Output]
 */
export class Command {
    /**
     * @param {number} id 0 for output of the shell between commands
     * @param {string} input
     * @param {O} output
     * @param {number} startedAt
     */
    constructor(id, input, output, startedAt) {
        this.id = id;
        this.input = input;
        this.output = output;
        this.done = id === 0;
        /** @type {number | undefined} */
        this.exitCode = undefined;
        /** @type {{pgid: number, name?: string} | null} foreground job, while running */
        this.job = null;
        /** Set once the user asked to stop it. */
        this.stopping = false;
        /** When it was sent, and when its exit arrived, in ms (client clock). */
        this.startedAt = startedAt;
        /** @type {number | undefined} */
        this.endedAt = undefined;
        /**
         * @type {{state: PagerState, lines: number} | null} its output's
         *     reading, if it went to the pager
         */
        this.pager = null;
        /** Running long enough to show as running (see SLOW_MS). */
        this.slow = false;
    }

    /** Whether it's a command proper, not the shell's output between commands. */
    get isCommand() {
        return this.id !== 0;
    }
}

/**
 * @param {Command<any>} c
 * @returns {boolean} whether its pager may still read more
 */
export function paging(c) {
    return c.pager !== null && ["open", "paused", "reading"].includes(c.pager.state);
}

/**
 * Timers, injectable so tests can run time by hand.
 * @typedef {object} Clock
 * @property {() => number} now
 * @property {(f: () => void, ms: number) => number} setTimeout
 * @property {(id: number) => void} clearTimeout
 */

/** @type {Clock} */
const realClock = {
    now: () => Date.now(),
    setTimeout: (f, ms) => /** @type {number} */ (/** @type {unknown} */ (setTimeout(f, ms))),
    clearTimeout: (id) => clearTimeout(id),
};

/**
 * Events, besides "change" (anything the view shows may have changed):
 * - "pager", {command, from}: a command's pager changed state, from the
 *   state before (null at first).
 * - "searched", {command, found}: the server's answer to pagerSearch.
 * - "note", text: something to tell the user, with nowhere else to show.
 *
 * @template {Output} [O=Output]
 */
export class Session extends EventTarget {
    /**
     * @param {object} options
     * @param {(r: Request) => void} options.send to the server
     * @param {(isShell: boolean) => O} options.newOutput
     * @param {Clock} [options.clock]
     */
    constructor({send, newOutput, clock = realClock}) {
        super();
        this.send = send;
        this.newOutput = newOutput;
        this.clock = clock;
        /** @type {Command<O>[]} */
        this.commands = [];
        this.connected = false;
        /** @type {number | null} exit code once the shell has exited */
        this.closed = null;
        this.dir = "";
        this.shellName = "";
        /** Replaced, not changed, when the mode changes. */
        this.mode = {echo: true, canonical: true};
        /** @type {string[]} the shell's history, oldest first, plus commands run since */
        this.history = [];
        /** Whether the running command waits for line input; see settle. */
        this.waiting = false;
        /** When the running command last wrote or changed the mode. */
        this.stirredAt = 0;
        this.settleTimer = 0;
        /** @type {Command<O> | undefined} the command whose prompt is in front of the input */
        this.inline = undefined;
        /** Until the running command shows as running. */
        this.slowTimer = 0;
        this.nextId = 1;
        /** @type {Map<number, (c: Completions) => void>} waiting completion requests */
        this.completing = new Map();
        this.nextRequest = 1;
        /** The size last sent; 0 until then. */
        this.cols = 0;
        this.rows = 0;
    }

    /** The command that hasn't finished yet, if any. */
    get running() {
        return this.commands.find((c) => !c.done);
    }

    /**
     * Whether the running command seems to be asking for something: waiting
     * for input after a prompt ("Name: ", "Continue? [Y/n] ") or with echo
     * off (a password). Only then is the input highlighted: plenty of
     * commands run a while, waiting on nothing the user could type.
     */
    get prompting() {
        return this.waiting && (!this.mode.echo || Boolean(this.running?.output.promptText()));
    }

    /** Password prompts get a masked field instead of the editor. */
    get secret() {
        return this.waiting && !this.mode.echo;
    }

    /** Commands proper, without the shell's output between them. */
    get commandList() {
        return this.commands.filter((c) => c.isCommand);
    }

    /** @param {number} id */
    find(id) {
        return this.commands.find((c) => c.id === id);
    }

    changed() {
        this.dispatchEvent(new Event("change"));
    }

    /**
     * @param {string} type
     * @param {unknown} detail
     */
    emit(type, detail) {
        this.dispatchEvent(new CustomEvent(type, {detail}));
    }

    /** @param {boolean} on */
    setConnected(on) {
        this.connected = on;
        if (on && this.cols) this.send({type: "resize", cols: this.cols, rows: this.rows});
        this.changed();
    }

    /**
     * The size of the view, in characters; sent if it changed.
     * @param {number} cols
     * @param {number} rows
     */
    resize(cols, rows) {
        if (cols === this.cols && rows === this.rows) return;
        this.cols = cols;
        this.rows = rows;
        if (this.connected) this.send({type: "resize", cols, rows});
    }

    /**
     * Runs a command, unless one is running or the shell has exited.
     * @param {string} text
     * @returns {Command<O> | null} the command, if it ran
     */
    run(text) {
        if (this.closed !== null || this.running || text.trim() === "") return null;
        const id = this.nextId++;
        if (this.history.at(-1) !== text) this.history.push(text);
        const c = new Command(id, text, this.newOutput(false), this.clock.now());
        this.commands.push(c);
        // The server closes earlier pagers before running this.
        for (const p of this.commands) if (p.pager && paging(p)) p.pager.state = "closed";
        this.slowTimer = this.clock.setTimeout(() => {
            this.slowTimer = 0;
            c.slow = true;
            this.changed();
        }, SLOW_MS);
        this.stir();
        this.send({type: "run", id, command: text});
        this.changed();
        return c;
    }

    /**
     * Types into the running command's terminal.
     * @param {string} data
     */
    input(data) {
        if (this.closed !== null || !this.running) return false;
        this.send({type: "input", data});
        return true;
    }

    /** Ctrl-C to the running command, as typed. */
    interrupt() {
        if (!this.running) return false;
        this.send({type: "interrupt"});
        return true;
    }

    /** Ctrl-D: end of input to the running command. */
    eof() {
        return this.input("\x04");
    }

    /** Ends the running command, by signals, until it does. */
    stop() {
        const c = this.running;
        if (!c) return false;
        c.stopping = true;
        this.send({type: "stop"});
        this.changed();
        return true;
    }

    /**
     * Completions for the end of before, the text before the cursor: from the
     * shell, or from a running program that reads keys.
     * @param {string} before
     * @returns {Promise<Completions | null>}
     */
    complete(before) {
        if (!this.connected || (this.running && this.mode.canonical)) return Promise.resolve(null);
        const id = this.nextRequest++;
        this.send({type: "complete", id, command: before});
        return new Promise((resolve) => this.completing.set(id, resolve));
    }

    /**
     * Reads more of a command's paged output.
     * @param {Command<O>} c
     * @param {number} lines
     */
    pagerMore(c, lines) {
        if (c.pager?.state !== "paused") return;
        c.pager.state = "reading";
        this.send({type: "pager", id: c.id, action: "more", lines});
    }

    /**
     * Reads on in a command's paged output to the next line with query:
     * answered by "searched".
     * @param {Command<O>} c
     * @param {string} query
     */
    pagerSearch(c, query) {
        if (!c.pager || !paging(c)) return;
        c.pager.state = "reading";
        this.send({type: "pager", id: c.id, action: "search", query});
        this.changed();
    }

    /** @param {Command<O>} c */
    closePager(c) {
        this.send({type: "pager", id: c.id, action: "close"});
    }

    /**
     * Opens a file link from output, on the server's desktop.
     * @param {string} uri
     */
    open(uri) {
        this.send({type: "open", uri});
    }

    /** @param {Update} u */
    apply(u) {
        switch (u.type) {
            case "hello":
                this.shellName = u.shell;
                this.dir = u.dir;
                this.send({type: "history"});
                break;
            case "history":
                // Commands run while it was on its way were run after bash
                // answered, so they follow.
                this.history = [...(u.entries ?? []), ...this.history];
                return;
            case "completions":
                this.completing.get(u.id)?.({word: u.word ?? "", items: u.items ?? []});
                this.completing.delete(u.id);
                return;
            case "output":
                if (u.id === 0) {
                    this.shellOutput().append(u.stream, u.data);
                } else {
                    this.find(u.id)?.output.append(u.stream, u.data);
                    this.stir();
                }
                return;
            case "exit":
                this.finish(u.id, u.code);
                this.dir = u.dir;
                break;
            case "pager": {
                const c = this.find(u.id);
                if (!c) return;
                if (u.state === "found" || u.state === "notfound") {
                    this.emit("searched", {command: c, found: u.state === "found"});
                    return;
                }
                const from = c.pager?.state ?? null;
                c.pager = {state: u.state, lines: u.lines};
                this.emit("pager", {command: c, from});
                break;
            }
            case "screen":
                this.find(u.id)?.output.setFullScreen(u.alternate);
                return;
            case "job": {
                const c = this.find(u.id);
                if (!c || c.done) return;
                c.job = {pgid: u.pgid, name: u.name};
                break;
            }
            case "mode":
                this.mode = {echo: u.echo, canonical: u.canonical};
                this.stir();
                break;
            case "closed":
                for (const resolve of this.completing.values()) resolve({word: "", items: []});
                this.completing.clear();
                this.closed = u.code;
                for (const c of this.commands) c.done = true;
                this.settle();
                break;
            case "error":
                if (u.id !== undefined) {
                    this.find(u.id)?.output.append("stderr", `console: ${u.message}\n`);
                    this.finish(u.id, -1);
                } else {
                    this.emit("note", u.message);
                }
                return;
            default: {
                // Exhaustiveness check: tsc errors here if a case is missing.
                /** @type {never} */ const unreachable = u;
                return unreachable;
            }
        }
        this.changed();
    }

    /**
     * @param {number} id
     * @param {number} code
     */
    finish(id, code) {
        const c = this.find(id);
        if (!c) return;
        c.done = true;
        c.exitCode = code;
        c.endedAt = this.clock.now();
        c.job = null;
        c.output.flush();
        this.clock.clearTimeout(this.slowTimer);
        this.slowTimer = 0;
        this.settle();
        this.changed();
    }

    /**
     * Output of the shell itself, between commands: the current shell block,
     * or a new one if a command ran since the last.
     */
    shellOutput() {
        let last = this.commands.at(-1);
        if (last?.id !== 0) {
            last = new Command(0, "", this.newOutput(true), this.clock.now());
            this.commands.push(last);
            this.changed();
        }
        return last.output;
    }

    /** The running command wrote, or changed the mode: it isn't waiting. */
    stir() {
        this.stirredAt = this.clock.now();
        this.settle();
    }

    /**
     * Works out whether the running command waits for line input: in
     * canonical mode, with output and mode still for QUIET_MS. Only then is
     * its partial line a prompt, and no echo a password.
     */
    settle() {
        const running = this.running;
        const quietFor = this.clock.now() - this.stirredAt;
        const waiting = Boolean(running) && this.mode.canonical && quietFor >= QUIET_MS;
        if (!waiting && running && this.mode.canonical && !this.settleTimer) {
            this.settleTimer = this.clock.setTimeout(() => {
                this.settleTimer = 0;
                this.settle();
            }, QUIET_MS - quietFor);
        }
        // While a command reads lines, its prompt ("Name: ") goes in front
        // of the input. Programs in raw mode echo typing themselves.
        const inline = waiting ? running : undefined;
        if (inline !== this.inline) {
            this.inline?.output.setInlinePrompt(false);
            inline?.output.setInlinePrompt(true);
            this.inline = inline;
        }
        if (waiting !== this.waiting) {
            this.waiting = waiting;
            this.changed();
        }
    }
}
