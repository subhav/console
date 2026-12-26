/**
 * <rag-console>: the commands, each in its cells, and the prompt.
 *
 * The shell session's state is in a Session (session.js), which renders
 * nothing; this element draws its commands. What's only the view's is in
 * controllers: the Scroller (scroller.js), the Selection (selection.js)
 * and the find bar (find-bar.js). Feedback with nowhere else to show, like
 * "Copied", goes out as a "note" event; and what's its window's to do, as
 * "palette", "newwindow" and "openfile" events (client.js, page.js, app-window.js).
 *
 * A window may have several, of which one is in front: the others, in an
 * element of the class "behind", leave the page's keys alone.
 */
import {LitElement, html, nothing} from "lit";
import {createPrompt, highlighted} from "./editor.js";
import {OutputView} from "./output.js";
import {Scroller} from "./scroller.js";
import {inputIcon} from "./icons.js";

/** @typedef {import("./session.js").Command<OutputView>} Command */

/** Whether the focus is where a console that starts shouldn't take it from: a palette, an address being typed. */
function elsewhere() {
    return document.activeElement !== document.body && !document.activeElement?.closest("rag-console");
}

export class ConsoleElement extends LitElement {
    /** @param {import("./session.js").Session<OutputView>} session */
    constructor(session) {
        super();
        this.session = session;
        /** Where the shell is starting, if it's another machine. */
        this.connectingTo = "";
        this.scroller = new Scroller(this);
        /**
         * Goes back (or forward) a directory, from an empty line: by the
         * shell, unless what the console is in has a history of its own.
         * @type {(back: boolean) => void}
         */
        this.move = (back) => session.move(back);
        /** Whether the console has been drawn: see starting. */
        this.drawn = false;
        /** @type {WeakMap<Command, HTMLElement>} each command's highlighted input, made once */
        this.inputViews = new WeakMap();
        const {view, dispose} = createPrompt({
            onSubmit: (text) => this.submit(text),
            // To the running command, or else ending the shell.
            onEOF: () => session.input("\x04") || session.end(),
            onSuspend: () => session.suspend(),
            // While a command runs, the prompt is its input: its program's
            // history, not the shell's, and completion only from a program
            // that reads the line in readline.
            history: () => (session.running ? session.running.history : session.history),
            complete: (before) => session.complete(before),
            suggest: (line) => session.suggest(line),
            move: (back) => this.move(back),
        });
        this.prompt = view;
        this.disposePrompt = dispose;
        session.on("change", () => this.requestUpdate());
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    dispose() {
        this.remove();
        this.scroller.dispose();
        this.disposePrompt();
        for (const c of this.session.commands) c.output.dispose();
    }

    /** Whether another console is in front of it. */
    get behind() {
        return this.closest(".behind") !== null;
    }

    /**
     * The output of a new command, for the session.
     * @param {number} id 0 for the shell's own
     * @param {string} dir where it ran
     */
    newOutput(id, dir) {
        return new OutputView({
            isShell: id === 0,
            range: (cell, from, to) => this.session.lines(id, cell, from, to),
            dir,
            onFold: () => this.requestUpdate(),
            // Whether the session's prompting changed with it.
            onPrompt: () => this.session.emit("change"),
            onRender: () => {
                this.scroller.follow();
            },
            onLoad() {},
        });
    }

    /**
     * A command's element, once it's drawn: what its output is in.
     * @param {Command} c
     */
    commandEl(c) {
        return /** @type {HTMLElement | null} */ (c.output.el.closest(".command"));
    }

    /**
     * Focuses where the user types: the password field if there is one, else the prompt.
     * @param {FocusOptions} [options]
     */
    focusInput(options) {
        this.prompt.focus();
    }

    /**
     * Enter in the prompt: run a command, or send a line to the running one.
     * @param {string} text
     */
    submit(text) {
        if (this.session.line(text)) return;
        if (!this.session.run(text)) return;
        this.scroller.toEnd();
    }

    /**
     * Double-clicking a command's input folds or unfolds its output.
     * @param {MouseEvent} e
     * @param {Command} c
     */
    toggleOutput(e, c) {
        if ((/** @type {Element} */ (e.target)).closest(".markers")) return;
        // The double-click also selected a word; that's not what it was for.
        getSelection()?.removeAllRanges();
        c.output.toggleCollapsed();
        this.requestUpdate();
    }

    updated() {
        // The prompt takes the focus once it's drawn: but not from outside
        // the page, if that's in something else, such as an editor.
        if (!this.drawn && !this.starting) {
            this.drawn = true;
            if (document.hasFocus() && !this.behind && !elsewhere()) this.prompt.focus();
        }
    }

    /**
     * Whether the first shell hasn't started yet: the window opens as the
     * app connects (to a host over ssh, say), and the console is drawn once
     * there's a shell.
     */
    get starting() {
        const {state, commands} = this.session;
        return state.is === "starting" && commands.length === 0;
    }

    render() {
        const session = this.session;
        return html`
            <div class="cells">
                ${this.starting ? this.renderStarting() : html`
                    <div class="commands" role="tree" aria-label="Commands">
                        ${session.commands.map((c) => this.renderCommand(c))}
                    </div>
                    ${this.renderPrompt()}
                    <div class="spacer" aria-hidden="true"></div>`}
                <span class="measure" aria-hidden="true">0000000000</span>
            </div>`;
    }

    /** What's there till the first shell starts: where it's connecting, or why it can't. */
    renderStarting() {
        const to = this.connectingTo;
        const {state} = this.session;
        const problem = state.is === "starting" && state.problem;
        return html`<div class="starting" role="status">
            <div>${to ? `Connecting to ${to}…` : "Starting…"}</div>
            ${problem ? html`<div class="problem">${problem}</div><div>Trying again…</div>` : nothing}
        </div>`;
    }

    /** @param {Command} c */
    renderCommand(c) {
        if (!c.isCommand) return c.output.el; // the shell's own output
        let inputView = this.inputViews.get(c);
        if (!inputView) {
            inputView = highlighted(c.input);
            this.inputViews.set(c, inputView);
        }
        const hasOutput = c.output.foldable.length > 0;
        return html`<div class="command" data-id=${c.id}
                role="treeitem"
                aria-expanded=${hasOutput ? String(!c.output.collapsed) : nothing} aria-label=${c.input}>
            <div class="cell input" @dblclick=${(/** @type {MouseEvent} */ e) => this.toggleOutput(e, c)}>
                <span class="gutter">${inputIcon}</span>
                <div class="body">${inputView}</div>
            </div>
            ${c.output.el}
            ${c.opened.map((url) => infoRow(html`Opened in your browser: <a class="link web" href=${url} target="_blank" rel="noopener noreferrer">${url}</a>`))}
        </div>`;
    }

    renderPrompt() {
        const session = this.session;
        if (session.ended || session.state.is === "away") {
            return infoRow(session.why);
        }
        // Input to a command, until it's run a while, looks like the prompt.
        const command = session.running;
        const running = Boolean(command && (command.slow || session.waiting));
        const dir = session.folder;
        return html`
            <div class="cell current ${running ? "stdin" : "idle"}"
                title=${running ? "Input to the running command. Ctrl-C interrupts, Ctrl-D sends EOF, Ctrl-Z suspends." : ""}>
                <span class="gutter">${running ? inputIcon : html`<span class="dir" title=${session.dir}><bdi>${dir}</bdi></span>${inputIcon}`}</span>
                <div class="body">${this.prompt.dom}</div>
            </div>`;
    }
}

/**
 * A row of the console's own, about the output above it.
 * @param {unknown} content
 */
function infoRow(content) {
    return html`<div class="cell info"><span class="gutter"></span><div class="body">${content}</div></div>`;
}

customElements.define("rag-console", ConsoleElement);
