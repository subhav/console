/**
 * The shell session as the client knows it: its commands and their state,
 * the terminal's mode, history, pagers, and the rules for when a running
 * command waits for input. No DOM: it's given a way to send to the server
 * and a way to make each command's output, fed the server's updates
 * through apply(), and tells whoever listens with on().
 *
 * @typedef {import("./protocol").Update} Update
 * @typedef {import("./protocol").Request} Request
 * @typedef {import("./protocol").Stream} Stream
 * @typedef {{word: string, items: import("./protocol").Completion[]}} Completions
 */

/** How long a command runs before it shows as running. */
export const SLOW_MS = 200;
/**
 * What the session needs of a command's output. The view's OutputView is
 * one; tests use a plain object.
 * @typedef {object} Output
 * @property {(u: Extract<Update, {type: "cell" | "lines" | "dropped" | "live" | "footer" | "output"}>) => void} apply
 *     an update of the output from the server
 * @property {(text: string) => void} note a line of the client's own
 * @property {() => void} flush
 * @property {(on: boolean, size?: {cols: number, rows: number}) => void} setFullScreen
 * @property {(cols: number, rows: number) => void} resize its full screen, if it has one: at once, as what's drawn for
 *     the size may come with it (Wails' streams hand over several updates in one go)
 * @property {(on: boolean) => void} setInlinePrompt in front of the input,
 *     the last line, while the command waits for a line
 * @property {() => string} promptText that line, while it's in front
 */

/**
 * @typedef {"open" | "paused" | "reading" | "end" | "closed"} PagerState
 *     the server's states, and "reading": asked for more, not yet paused
 */

/**
 * A terminal's line discipline, as a command's starts. lineEditor: the
 * program reads a line in a line editor the server drives (readline), so
 * it's given lines, as in canonical mode. waiting: it's waiting for one.
 * @typedef {Readonly<{echo: boolean, canonical: boolean, lineEditor: boolean, waiting: boolean}>} Mode
 * @type {Mode}
 */
const COOKED = Object.freeze({echo: true, canonical: true, lineEditor: false, waiting: false});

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
     * @param {string} [dir] the directory it ran in
     */
    constructor(id, input, output, startedAt, dir = "") {
        this.id = id;
        this.input = input;
        this.dir = dir;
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
        /** Its terminal's line discipline. Replaced, not changed. */
        this.mode = COOKED;
        /** How its program wants keys and pastes sent, as it last said. */
        this.keys = {appCursor: false, bracketedPaste: false};
        /**
         * @type {string[]} its program's history, oldest first, from the
         *     server, and the lines typed to it since
         */
        this.history = [];
        /** What history was last asked for: the job, and whether it was in readline then. */
        this.historyFor = "";
        /** How many of history the server's answer replaces, or null if it isn't awaited. */
        this.historyAnswers = /** @type {number | null} */ (null);
        this.cleared = false;
        /** @type {string[]} web pages it opened, in the user's browser */
        this.opened = [];
    }

    /** Whether it's a command proper, not the shell's output between commands. */
    get isCommand() {
        return this.id !== 0;
    }
}

/**
 * A folder, with home as ~.
 * @param {string} dir
 * @param {string} home "" if it isn't known
 */
export function shortDir(dir, home) {
    return home && (dir === home || dir.startsWith(`${home}/`)) ? `~${dir.slice(home.length)}` : dir;
}

/**
 * A folder's name, the last part of its path; "" for none.
 * @param {string} path
 */
export function baseName(path) {
    return path && (path.split("/").at(-1) || "/");
}

/**
 * @param {Command<any>} c
 * @returns {boolean} whether its pager may still read more
 */
export function paging(c) {
    return c.pager !== null && ["open", "paused", "reading"].includes(c.pager.state);
}

/**
 * What the session tells, with on().
 * @template {Output} O
 * @typedef {object} Events
 * @property {undefined} change anything shown may have changed
 * @property {{command: Command<O>, from: PagerState | null}} pager a
 *     command's pager changed state, from the one before (null at first)
 * @property {{command: Command<O>, found: boolean}} searched the server's
 *     answer to pagerSearch
 * @property {string} note something to tell the user, with nowhere else
 *     to show
 * @property {{command: Command<O> | null, url: string}} browse a program
 *     asked to open a web page, while command ran (null if none)
 * @property {string} unread lines typed to a command that ended without
 *     reading them
 * @property {Command<O>} clear the command cleared the terminal; and again,
 *     once it's done
 * @property {import("./protocol").Variable[]} variables the shell's, as askVariables asked
 * @property {undefined} exited the shell exited (see State)
 */

/**
 * How it is with the shell:
 * - "starting": it hasn't said hello, as the app may have yet to reach its
 *   host; problem is what's wrong, if the server said.
 * - "ready"
 * - "away": the connection was lost, and the session waits for it, to attach
 *   again; problem as before.
 * - "exited", with a status.
 * - "lost": with the connection, if it can't be attached to again; or since,
 *   as it ended; or on purpose: detached is then the session, still running.
 * @typedef {{is: "starting" | "away", problem: string} | {is: "ready"}
 *     | {is: "exited", code: number} | {is: "lost", why: string, detached: string}} State
 */

/**
 * What answers each request that's answered by an update with the same req.
 * @typedef {object} Answered
 * @property {import("./protocol").Completions} complete
 * @property {import("./protocol").Suggestion} suggest
 * @property {import("./protocol").Range} lines
 * @property {import("./protocol").FoundIn} find
 * @property {import("./protocol").Folders} folders
 * @property {import("./protocol").Explained} explain
 */

const LOST = "The connection was lost.";

/** @template {Output} [O=Output] */
export class Session extends EventTarget {
    /**
     * @param {(r: Request) => void} send to the server
     * @param {(id: number, dir: string) => O} newOutput for a new command (0:
     *     the shell's output), run in dir
     */
    constructor(send, newOutput) {
        super();
        this.send = send;
        this.newOutput = newOutput;
        /** @type {Command<O>[]} */
        this.commands = [];
        /** Whether the connection is open, though the shell may not be ready. */
        this.connected = false;
        /** @type {State} */
        this.state = {is: "starting", problem: ""};
        /** @type {"" | "end" | "detach"} what the user asked, to leave: the shell to end (Ctrl-D), or to go on without this window */
        this.leaving = "";
        this.dir = "";
        /** The shell's name, once it says hello. */
        this.shellName = "";
        /** The session's, to attach to it again, if the server says. */
        this.id = "";
        /** @type {import("./protocol").Host} what its host says of itself */
        this.about = {type: "host"};
        /** How a program on the shell's machine reads what was run, if it can: "console log". */
        this.log = "";
        /** The user's home folder, on the shell's machine. */
        this.home = "";
        /** The shell's machine's name, if the user is at another (over ssh). */
        this.host = "";
        /** @type {import("./protocol.js").Shown[]} the shell's state worth showing: its venv, say */
        this.status = [];
        /** @type {Omit<import("./protocol").Activity, "type">} what a program says it's doing: no state, if none does */
        this.activity = {};
        /** The top folder of the repo the shell's in, or "". */
        this.root = "";
        /** Whether move has a folder to go to. */
        this.back = false;
        this.forward = false;
        /** @type {string[]} the shell's history, oldest first, plus commands run since */
        this.history = [];
        /** @type {Command<O> | undefined} the command whose prompt is in front of the input */
        this.inline = undefined;
        /** Until the running command shows as running. */
        this.slowTimer = 0;
        this.nextId = 1;
        /**
         * Requests waiting for their answers, by req; see ask.
         * @type {Map<number, (answer: any) => void>}
         */
        this.asking = new Map();
        // Clients of one session are sent each other's answers from the shell:
        // they start apart.
        this.nextRequest = Math.floor(Math.random() * 1e9);
        /** The size last sent; 0 until then. */
        this.cols = 0;
        this.rows = 0;
        /** @type {{fg: string, bg: string} | null} the colors last set */
        this.colors = null;
        /** @type {{cols: number, rows: number} | null} the terminal's size, if the server says: another window's, if that's active */
        this.terminal = null;
        /** Whether this window is the last to use the shell, of those the session's in. */
        this.active = true;
        /** How many of history the server's answer replaces, or null if it isn't awaited. */
        this.historyAnswers = /** @type {number | null} */ (null);
    }

    /** The command that hasn't finished yet, if any. */
    get running() {
        return this.commands.find((c) => !c.done);
    }

    /** Whether there's a shell, to use. */
    get ready() {
        return this.state.is === "ready";
    }

    /** Whether the shell is gone, for good. */
    get ended() {
        return this.state.is === "exited" || this.state.is === "lost";
    }

    /** What to say of why there's no shell to use: "" if there is. */
    get why() {
        const {state} = this;
        switch (state.is) {
            case "ready": return "";
            case "exited": return `Shell exited${state.code ? ` (${state.code})` : ""}.`;
            case "lost": return state.why;
            default: return [state.is === "away" ? `${LOST} Reconnecting…` : "Connecting…", state.problem].filter(Boolean).join("\n");
        }
    }

    /** The running command's terminal's line discipline. */
    get mode() {
        return this.running?.mode ?? COOKED;
    }

    /** Whether the running command waits for a line: its partial line is then a prompt. */
    get waiting() {
        return this.mode.waiting;
    }

    /**
     * Whether the running command seems to be asking for something: waiting
     * for input after a prompt ("Name: ", "Continue? [Y/n] ") or with echo
     * off (a password). Only then is the input highlighted: plenty of
     * commands run a while, waiting on nothing the user could type.
     */
    get prompting() {
        return this.waiting && (this.secret || Boolean(this.running?.output.promptText()));
    }

    /**
     * The running command reads keys (its terminal is in non-canonical
     * mode): each key goes to it as it's typed, and it shows what it likes,
     * with its cursor where it puts it.
     */
    get raw() {
        const c = this.running;
        return Boolean(c && !c.mode.canonical && !c.mode.lineEditor);
    }

    /** Password prompts get a masked field instead of the editor. */
    get secret() {
        return this.waiting && this.mode.canonical && !this.mode.echo;
    }

    /** Commands proper, without the shell's output between them. */
    get commandList() {
        return this.commands.filter((c) => c.isCommand);
    }

    /**
     * Calls f with each event of a type, and its detail.
     * @template {keyof Events<O>} K
     * @param {K} type
     * @param {(detail: Events<O>[K]) => void} f
     */
    on(type, f) {
        this.addEventListener(type, (e) => f(/** @type {CustomEvent} */ (e).detail));
    }

    /**
     * @template {keyof Events<O>} K
     * @param {K} type
     * @param {Events<O>[K]} [detail]
     */
    emit(type, detail) {
        this.dispatchEvent(new CustomEvent(type, {detail}));
    }

    /**
     * What to paste to a program on the shell's machine, such as a coding
     * agent, for it to read a command and its output; or without one, all.
     * @param {Command<O>} [c]
     */
    reference(c) {
        if (!c) return `What I ran: \`${this.log} ${this.id}\``;
        const [line, ...more] = c.input.split("\n");
        return `Output of \`${line}${more.length ? " …" : ""}\`: \`${this.log} ${this.id}/${c.id}\``;
    }

    /**
     * A folder on the shell's machine, with home as ~.
     * @param {string} dir
     */
    short(dir) {
        return shortDir(dir, this.home);
    }

    /**
     * Where commands run: the folder, home as ~, after the machine's name if
     * it's another.
     */
    where() {
        const dir = this.short(this.dir);
        return this.host ? `${this.host}:${dir}` : dir;
    }

    /**
     * The shell's folder as the prompt shows it: its name; in a repo, its
     * path from the repo's own folder ("console/web/src").
     */
    get folder() {
        const {dir, root} = this;
        if (root && (dir === root || dir.startsWith(`${root}/`))) return baseName(root) + dir.slice(root.length);
        return baseName(dir);
    }

    /** What to call it, briefly: the command that runs, once it has for a while; or its folder, and the shell. */
    get label() {
        const {running, dir, shellName} = this;
        const command = running?.slow && running.input.trim().split("\n")[0];
        return command || [baseName(this.short(dir)), shellName].filter(Boolean).join(" - ");
    }

    /** @param {number} id */
    find(id) {
        return this.commands.find((c) => c.id === id);
    }

    /**
     * The connection opened or closed. Closed without the shell exiting,
     * the session waits to be attached to again, if it can be; else its
     * shell is lost, and it has ended.
     * @param {boolean} on
     */
    setConnected(on) {
        this.connected = on;
        if (on) {
            if (this.cols) this.send({type: "resize", cols: this.cols, rows: this.rows});
            if (this.colors) this.send({type: "colors", ...this.colors});
        } else {
            this.answerAll();
            if (this.ready && this.id) this.state = {is: "away", problem: ""};
            else if (this.ready) this.lose("The connection was lost, and the shell with it.");
        }
        this.emit("change");
    }

    /**
     * The session's shell is lost to the client, for why.
     * @param {string} why
     */
    lose(why) {
        this.state = {is: "lost", why, detached: this.leaving === "detach" ? this.id : ""};
        this.id = "";
        for (const c of this.commands) if (!c.done) this.finish(c.id, -1);
    }

    /** Forgets the commands, and what was typed, for the session as it is now. */
    reset() {
        clearTimeout(this.slowTimer);
        this.inline = undefined;
        this.commands = [];
        this.history = [];
        this.nextId = 1;
    }

    /**
     * Sends a request that the server answers.
     * @template {keyof Answered} T
     * @param {T} type
     * @param {Omit<Extract<Request, {type: T}>, "type" | "req">} fields
     * @returns {Promise<Answered[T] | null>} null if the connection is lost first
     */
    ask(type, fields) {
        if (!this.connected) return Promise.resolve(null);
        const req = this.nextRequest++;
        return new Promise((resolve) => {
            this.asking.set(req, resolve);
            this.send(/** @type {any} */ ({type, req, ...fields}));
        });
    }

    /** Answers requests waiting for one with none. */
    answerAll() {
        for (const resolve of this.asking.values()) resolve(null);
        this.asking.clear();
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
     * The colors of the text and the background, which programs that ask
     * the terminal are told; sent if they changed.
     * @param {string} fg
     * @param {string} bg
     */
    setColors(fg, bg) {
        if (this.colors?.fg === fg && this.colors?.bg === bg) return;
        this.colors = {fg, bg};
        if (this.connected) this.send({type: "colors", fg, bg});
    }

    /**
     * Runs a command, unless one is running or the shell has exited.
     * @param {string} text
     * @returns {Command<O> | null} the command, if it ran
     */
    run(text) {
        if (this.ended || this.state.is === "away" || this.running || text.trim() === "") return null;
        const c = this.begin(this.nextId, text, Date.now(), this.dir);
        this.send({type: "run", id: c.id, command: text});
        this.emit("change");
        return c;
    }

    /**
     * A command that begins now, here or in another window.
     * @param {number} id
     * @param {string} text
     * @param {number} startedAt
     * @param {string} dir
     */
    begin(id, text, startedAt, dir) {
        if (this.history.at(-1) !== text) this.history.push(text);
        const c = this.add(id, text, startedAt, dir);
        // The server closes earlier pagers before running it.
        for (const p of this.commands) if (p.pager && paging(p)) p.pager.state = "closed";
        this.slowTimer = setTimeout(() => {
            c.slow = true;
            this.emit("change");
        }, SLOW_MS);
        return c;
    }

    /**
     * @param {number} id
     * @param {string} text
     * @param {number} startedAt
     * @param {string} dir
     */
    add(id, text, startedAt, dir) {
        const c = new Command(id, text, this.newOutput(id, dir), startedAt, dir);
        this.commands.push(c);
        this.nextId = Math.max(this.nextId, id + 1);
        return c;
    }

    /**
     * Types into the running command's terminal.
     * @param {string} data
     */
    input(data) {
        const c = this.running;
        if (!c) return false;
        this.send({type: "input", id: c.id, data});
        return true;
    }

    /**
     * Ends the shell's input, between commands, as Ctrl-D does at a prompt.
     * @returns {boolean} whether it was ended
     */
    end() {
        if (!this.connected || this.ended || this.running) return false;
        this.leaving = "end";
        this.send({type: "eof"});
        return true;
    }

    /**
     * Leaves the session running, for another window to attach to: it says
     * gone, once it's left.
     */
    detach() {
        if (!this.ready) return;
        this.leaving = "detach";
        this.send({type: "detach"});
    }

    /**
     * A line typed to the running command, which joins its history.
     * @param {string} text
     */
    line(text) {
        const c = this.running;
        if (!c || !this.input(text + "\n")) return false;
        for (const line of text.split("\n")) {
            if (line.trim() !== "" && c.history.at(-1) !== line) c.history.push(line);
        }
        return true;
    }

    /**
     * Asks for the history of the program command c runs, once for each job
     * and once more when it's found to read lines in a line editor, by when
     * it has surely started.
     * @param {Command<O>} c
     */
    askHistory(c) {
        if (!c.job?.pgid) return;
        const was = `${c.job.pgid} true`;
        const key = c.historyFor === was ? was : `${c.job.pgid} ${c.mode.lineEditor}`;
        if (c.historyFor === key) return;
        c.historyFor = key;
        c.historyAnswers = c.history.length;
        this.send({type: "history", id: c.id});
    }

    /** Ctrl-C to the running command, as typed. */
    interrupt() {
        const c = this.running;
        if (!c) return false;
        this.send({type: "interrupt", id: c.id});
        return true;
    }

    /** Ctrl-Z to the running command, as typed. */
    suspend() {
        const c = this.running;
        if (!c) return false;
        this.send({type: "suspend", id: c.id});
        return true;
    }

    /** Ends the running command, by signals, until it does. */
    stop() {
        const c = this.running;
        if (!c) return false;
        c.stopping = true;
        this.send({type: "stop", id: c.id});
        this.emit("change");
        return true;
    }

    /**
     * Completions for the end of before, the text before the cursor: from the
     * shell, or from a running program that reads a line in readline.
     * @param {string} before
     * @returns {Promise<Completions | null>}
     */
    async complete(before) {
        const running = this.running;
        if (running && !running.mode.lineEditor) return null;
        const u = await this.ask("complete", {command: before, id: running?.id});
        return u && {word: u.word ?? "", items: u.items ?? []};
    }

    /**
     * Final lines from to to of a cell of command id's output, as the
     * server keeps them.
     * @param {number} id
     * @param {number} cell
     * @param {number} from
     * @param {number} to
     * @returns {Promise<import("./style.js").Line[] | string>} or why it has none
     */
    async lines(id, cell, from, to) {
        const u = await this.ask("lines", {id, cell, from, to});
        return u ? u.message ?? u.content ?? [] : LOST;
    }

    /**
     * Finds query in all the output the server keeps.
     * @param {string} query
     * @returns {Promise<import("./protocol").Found[]>}
     */
    async findInOutput(query) {
        return (await this.ask("find", {query}))?.found ?? [];
    }

    /**
     * What the shell suggests for a command line being typed, with the
     * cursor at its end: a longer line, or "" for none. Only between
     * commands.
     * @param {string} line
     * @returns {Promise<string>}
     */
    async suggest(line) {
        if (this.running || !line) return "";
        return (await this.ask("suggest", {command: line}))?.data ?? "";
    }

    /**
     * Back (or forward) through the directories the shell has been in,
     * between commands.
     * @param {boolean} back
     */
    move(back) {
        if (this.ready && !this.running) this.send({type: "dir", action: back ? "prev" : "next"});
    }

    /**
     * To a folder, as cd goes, between commands: a path from the shell's, or
     * from home (~).
     * @param {string} dir
     */
    goTo(dir) {
        if (this.ready && !this.running) this.send({type: "dir", action: "to", dir});
    }

    /**
     * The folders a path being typed may go on to.
     * @param {string} path
     * @returns {Promise<string[]>}
     */
    async folders(path) {
        return (await this.ask("folders", {path}))?.folders ?? [];
    }

    /**
     * Whether there's such a folder; or if the connection is lost, there may be.
     * @param {string} path
     */
    async hasFolder(path) {
        const told = await this.ask("folders", {path});
        return !told || path === "/" || Boolean(told.folders?.includes(path));
    }

    /**
     * What the man pages say of a word that may go on from before, a command
     * line: null if nothing.
     * @param {string} before
     * @param {string} word
     * @returns {Promise<import("./protocol").Explained | null>}
     */
    async explain(before, word) {
        const u = await this.ask("explain", {command: before, word});
        return u?.text ? u : null;
    }

    /** Asks for the shell's variables, between commands: a "variables" event. */
    askVariables() {
        if (this.ready && !this.running) this.send({type: "variables"});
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
        this.emit("change");
    }

    /** @param {Update} u */
    apply(u) {
        switch (u.type) {
            case "host":
                this.about = u;
                this.home = u.home ?? "";
                this.host = u.name ?? "";
                break;
            case "hello":
                if (u.attached) this.reset();
                this.id = u.session ?? "";
                this.state = {is: "ready"};
                this.shellName = u.shell;
                this.log = u.log ?? "";
                this.dir = u.dir;
                this.historyAnswers = 0;
                this.send({type: "history"});
                break;
            case "history": {
                // The shell's, or a program's; with what was run, or typed to
                // it, since asking.
                const of = u.id === undefined ? this : this.find(u.id);
                if (!of || of.historyAnswers === null) return;
                of.history = [...(u.entries ?? []), ...of.history.slice(of.historyAnswers)];
                of.historyAnswers = null;
                return;
            }
            case "completions":
            case "suggestion":
            case "range":
            case "found":
            case "folders":
            case "explained":
                this.asking.get(u.req)?.(u);
                this.asking.delete(u.req);
                return;
            case "variables":
                this.emit("variables", u.variables ?? []);
                return;
            case "cell":
            case "lines":
            case "dropped":
            case "live":
            case "footer":
            case "output":
                if (u.id === 0) {
                    // A new cell after a command is a new Command's (id 0).
                    (u.type === "cell" ? this.shellOutput() : this.commands.findLast((c) => c.id === 0)?.output)?.apply(u);
                } else {
                    this.find(u.id)?.output.apply(u);
                }
                return;
            case "exit":
                this.finish(u.id, u.code);
                this.dir = u.dir;
                if (u.unread && this.active) this.emit("unread", u.unread);
                break;
            case "clear": {
                const c = u.id && this.find(u.id);
                if (!c) return;
                c.cleared = true;
                c.output.flush(); // it matters if there's any
                this.emit("clear", c);
                return;
            }
            case "command": {
                if (u.new) {
                    this.begin(u.id, u.command, u.started, u.dir ?? "");
                    break;
                }
                const c = this.add(u.id, u.command, u.started, u.dir ?? "");
                if (u.code !== undefined) {
                    c.done = true;
                    c.exitCode = u.code;
                    c.endedAt = u.ended;
                } else {
                    c.slow = true; // it was running before the client came
                }
                break;
            }
            case "gone":
                this.answerAll();
                this.lose(u.message);
                break;
            case "dir":
                this.dir = u.dir;
                break;
            case "status":
                this.status = u.status ?? [];
                this.root = u.root ?? "";
                this.back = Boolean(u.back);
                this.forward = Boolean(u.forward);
                break;
            case "activity":
                this.activity = u;
                break;
            case "browse": {
                const c = u.id ? this.find(u.id) ?? null : null;
                c?.opened.push(u.url);
                this.emit("browse", {command: c, url: u.url});
                break;
            }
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
            case "terminal":
                this.terminal = {cols: u.cols, rows: u.rows};
                this.running?.output.resize(u.cols, u.rows);
                this.active = u.active;
                break;
            case "screen":
                this.find(u.id)?.output.setFullScreen(u.alternate, this.terminal ?? undefined);
                break;
            case "keys": {
                const c = this.find(u.id);
                if (c) c.keys = {appCursor: u.appCursor, bracketedPaste: u.bracketedPaste};
                break;
            }
            case "job": {
                const c = this.find(u.id);
                if (!c || c.done) return;
                c.job = {pgid: u.pgid, name: u.name};
                this.askHistory(c);
                break;
            }
            case "mode": {
                const c = this.find(u.id);
                if (!c || c.done) return;
                c.mode = {echo: u.echo, canonical: u.canonical, lineEditor: u.lineEditor, waiting: u.waiting};
                this.askHistory(c);
                this.placePrompt();
                break;
            }
            case "closed":
                this.answerAll();
                this.state = {is: "exited", code: u.code};
                for (const c of this.commands) c.done = true;
                this.placePrompt();
                this.emit("exited");
                break;
            case "error":
                if (u.id !== undefined) {
                    this.find(u.id)?.output.note(`console: ${u.message}`);
                    this.finish(u.id, -1);
                } else if (this.state.is === "starting" || this.state.is === "away") {
                    this.state = {...this.state, problem: u.message};
                    this.emit("change");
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
        this.emit("change");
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
        c.endedAt = Date.now();
        c.job = null;
        // A program that ends without leaving the full screen leaves it.
        c.output.setFullScreen(false);
        c.output.flush();
        clearTimeout(this.slowTimer);
        this.placePrompt();
        this.emit("change");
        if (c.cleared) this.emit("clear", c);
    }

    /**
     * Output of the shell itself, between commands: the last Command's,
     * or a new one if a command ran since the last.
     */
    shellOutput() {
        let last = this.commands.at(-1);
        if (last?.id !== 0) {
            last = new Command(0, "", this.newOutput(0, this.dir), Date.now());
            this.commands.push(last);
            this.emit("change");
        }
        return last.output;
    }

    /**
     * While a command waits for a line, its prompt ("Name: ") goes in front
     * of the input. Programs in raw mode echo typing themselves.
     */
    placePrompt() {
        const inline = this.waiting ? this.running : undefined;
        if (inline === this.inline) return;
        this.inline?.output.setInlinePrompt(false);
        inline?.output.setInlinePrompt(true);
        this.inline = inline;
    }
}
