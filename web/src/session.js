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
        /** When it was sent, and when its exit arrived, in ms (client clock). */
        this.startedAt = startedAt;
        /** @type {number | undefined} */
        this.endedAt = undefined;
        /** Running long enough to show as running (see SLOW_MS). */
        this.slow = false;
    }

    /** Whether it's a command proper, not the shell's output between commands. */
    get isCommand() {
        return this.id !== 0;
    }
}

/**
 * A folder's name, the last part of its path; "" for none.
 * @param {string} path
 */
export function baseName(path) {
    return path && (path.split("/").at(-1) || "/");
}

/**
 * What the session tells, with on().
 * @template {Output} O
 * @typedef {object} Events
 * @property {undefined} change anything shown may have changed
 * @property {string} note something to tell the user, with nowhere else
 *     to show
 */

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
        this.dir = "";
        /** Until the running command shows as running. */
        this.slowTimer = 0;
        this.nextId = 1;
    }

    /** The command that hasn't finished yet, if any. */
    get running() {
        return this.commands.find((c) => !c.done);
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

    /** @param {number} id */
    find(id) {
        return this.commands.find((c) => c.id === id);
    }

    /**
     * Runs a command, unless one is running or the shell has exited.
     * @param {string} text
     * @returns {Command<O> | null} the command, if it ran
     */
    run(text) {
        if (this.running || text.trim() === "") return null;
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
        const c = this.add(id, text, startedAt, dir);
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

    /** @param {Update} u */
    apply(u) {
        switch (u.type) {
            case "hello":
                this.dir = u.dir;
                break;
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
                break;
            case "dir":
                this.dir = u.dir;
                break;
            case "error":
                if (u.id !== undefined) {
                    this.find(u.id)?.output.note(`console: ${u.message}`);
                    this.finish(u.id, -1);
                } else {
                    this.emit("note", u.message);
                }
                return;
            default:
                return; // the rest, to come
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
        c.output.flush();
        clearTimeout(this.slowTimer);
        this.emit("change");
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
}
