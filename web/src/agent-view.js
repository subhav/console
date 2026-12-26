/**
 * <rag-agent>: a conversation with a coding agent (agent.js), drawn as a
 * console is: a question is a command, in the interface's font as it's in
 * words, and the answer its output. What the agent did for it is in between,
 * folded once it's done; what it runs or changes is a command within that
 * (agent-work.js). It fills a tab (agent-tab.js), or is beside a shell, in its
 * panel (console-tab.js), and then a command it suggests can go to the prompt.
 *
 * @typedef {import("./agent.js").About} About
 * @typedef {import("./agent.js").Did} Did
 * @typedef {import("./agent.js").Turn} Turn
 */
import {LitElement, html, noChange, nothing} from "lit";
import {commandOf, outline, outputOf, readOf, summary, textOf} from "./agent-work.js";
import {diffLines} from "./diff.js";
import {highlighted} from "./editor.js";
import {inputIcon, outputIcon, ring, stopIcon, symbol} from "./icons.js";
import {appendLine} from "./line.js";
import {markdown} from "./markdown.js";
import {MenuElement} from "./menu.js";
import {menuText, platform} from "./platform.js";
import {RESERVE, beyond} from "./scroller.js";
import {shortDir} from "./session.js";
import {ago, formatDuration} from "./time.js";

/** What code for a shell is said to be in. */
const SHELL = /^(sh|bash|zsh|fish|shell)$/;
/** What's asked about a command, if nothing is. */
const EXPLAIN = "Explain this";
/** How many conversations there have been are listed, till there's more asked for. */
const RECENT = 8;
/** How many lines of a command's output are shown, the last, till there's more asked for; and of a change, the first. */
const LINES = {output: 8, change: 24};

export class AgentElement extends LitElement {
    heading = "Agent";

    /**
     * @param {import("./agent.js").Agent} agent
     * @param {object} [beside] what it can do to the shell it's beside, if it is
     * @param {(command: string) => void} beside.toPrompt puts a command in its prompt
     * @param {() => string} beside.reader the command that prints what was run in it (Session.reader)
     * @param {(id: string) => void} beside.toTab shows a conversation in a tab of its own, in place of here
     */
    constructor(agent, beside) {
        super();
        this.agent = agent;
        this.beside = beside;
        /** @type {About | null} the command the next question is about */
        this.about = null;
        /** Whether the end of the conversation stays in view. */
        this.follows = true;
        /** Whether all the conversations there have been are listed. */
        this.lists = false;
        /** @type {Set<object>} what the user has unfolded: a turn, a thing done */
        this.unfolded = new Set();
        /** @type {WeakMap<Turn, number>} the versions of turns that are drawn */
        this.drawn = new WeakMap();
        /** @type {WeakMap<object, {of: string, el: HTMLElement}>} what's drawn once: commands' text, and their output */
        this.texts = new WeakMap();
        /** Which question the prompt has again, from the last back; 0: none. */
        this.back = 0;
        /** Draws again as it works, for how long it has taken. */
        this.ticking = 0;
        this.redraw = () => this.requestUpdate();
        this.resized = new ResizeObserver(() => {
            for (const input of this.querySelectorAll(".stuck")) input.classList.remove("stuck"); // to be measured whole
            this.follow();
            this.stick();
        });
        this.resized.observe(this);
        agent.addEventListener("change", this.redraw);
        this.menu = new MenuElement(() => [
            {text: "New conversation", disabled: agent.unused, run: () => this.fresh()},
            {text: "Move to a tab", disabled: !agent.id || agent.state === "working", run: () => beside?.toTab(agent.id)},
        ]);
    }

    createRenderRoot() {
        return this;
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        clearInterval(this.ticking);
        this.ticking = 0;
    }

    /** It's gone, for good. */
    dispose() {
        this.agent.removeEventListener("change", this.redraw);
        this.agent.end();
        this.resized.disconnect();
        this.remove();
    }

    get input() {
        return /** @type {HTMLTextAreaElement | null} */ (this.querySelector("textarea"));
    }

    get scroller() {
        return /** @type {HTMLElement | null} */ (this.querySelector(".cells"));
    }

    focus() {
        this.input?.focus({preventScroll: true});
    }

    /** Leaves the conversation, for another. */
    fresh() {
        this.agent.fresh();
        this.focus();
    }

    /** One goes on typing after a button in the conversation. @param {MouseEvent} e */
    pressed(e) {
        if (/** @type {Element} */ (e.target).closest("button")) e.preventDefault();
    }

    /** A click on what's nothing to select or do is to type. @param {MouseEvent} e */
    clicked(e) {
        if (getSelection()?.isCollapsed && !/** @type {Element} */ (e.target).closest("a, button, select, textarea")) this.focus();
    }

    /** The next question is about a command. @param {About} about */
    ask(about) {
        this.about = about;
        this.requestUpdate();
        this.focus();
    }

    submit() {
        const {input, about, agent} = this;
        const text = input?.value.trim() || (about ? EXPLAIN : "");
        if (!input || !text) return;
        this.type("");
        this.about = null;
        this.follows = true;
        agent.ask(text, about, this.beside?.reader());
    }

    /** Puts something in the prompt, in place of what's there. @param {string} text */
    type(text) {
        const {input} = this;
        if (!input) return;
        input.value = text;
        this.back = 0;
        this.fit();
    }

    /** Has the prompt be as tall as what's in it, for a browser that doesn't by itself. */
    fit() {
        const {input} = this;
        if (!input || CSS.supports("field-sizing", "content")) return;
        input.style.height = "auto";
        input.style.height = `${input.scrollHeight}px`;
    }

    /** Stops what it's doing; what was still to be asked is the user's again. */
    stop() {
        const asked = this.agent.stop().map((q) => q.text);
        const {input} = this;
        if (input && asked.length) this.type([...asked, input.value].filter(Boolean).join("\n"));
        this.focus();
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.isComposing || e.ctrlKey || e.altKey || e.metaKey) return;
        const {input, agent} = this;
        if (e.key === "Enter" && !e.shiftKey) this.submit();
        else if (e.key === "Escape" && agent.state === "working") this.stop();
        else if (e.key === "Backspace" && this.about && !input?.value) this.unabout();
        else if ((e.key === "ArrowUp" || e.key === "ArrowDown") && !e.shiftKey && !input?.value.includes("\n")) {
            if (agent.turns.length) this.recall(e.key === "ArrowUp" ? 1 : -1);
            else this.step(e.key === "ArrowUp" ? -1 : 1);
        } else return;
        e.preventDefault();
        e.stopPropagation(); // Esc would close the panel
    }

    /** An earlier question, or a later one, into the prompt; but not over what the user has typed there. @param {number} by */
    recall(by) {
        const asked = this.agent.turns.map((t) => t.text).filter(Boolean);
        const at = this.back + by;
        if (this.input?.value && !this.back || at < 0 || at > asked.length) return;
        this.type(at ? asked[asked.length - at] : "");
        this.back = at;
    }

    /** Moves the focus along the conversations there have been, and the prompt after them. @param {number} by */
    step(by) {
        const all = /** @type {HTMLElement[]} */ ([...this.querySelectorAll(".recent button"), this.input]);
        all[all.indexOf(/** @type {HTMLElement} */ (document.activeElement)) + by]?.focus();
    }

    /** Brings the question before, or after, to the top of the view; after the last, the prompt. @param {number} by */
    toTurn(by) {
        const {scroller} = this;
        if (!scroller) return;
        const top = scroller.getBoundingClientRect().top;
        const at = [...this.querySelectorAll(".turn")].map((el) => Math.round(el.getBoundingClientRect().top - top));
        const to = by < 0 ? at.findLast((y) => y < -1) : at.find((y) => y > 1);
        const end = scroller.scrollHeight - scroller.clientHeight;
        scroller.scrollTo({top: to === undefined ? by < 0 ? 0 : end : scroller.scrollTop + to});
    }

    /** Back to where one types, and the end of the conversation. */
    toPrompt() {
        this.follows = true;
        this.requestUpdate();
        this.focus();
    }

    unabout() {
        this.about = null;
        this.requestUpdate();
        this.focus();
    }

    /**
     * Marks the questions that have been scrolled past, whose start stays at the
     * top, as a line, as a console's commands do (scroller.js).
     */
    stick() {
        const top = this.scroller?.getBoundingClientRect().top ?? 0;
        const inputs = /** @type {HTMLElement[]} */ ([...this.querySelectorAll(".turn > .cell.input")]);
        const measured = inputs.map((input) => {
            const by = beyond(input, 1);
            return {input, by, stuck: /** @type {HTMLElement} */ (input.parentElement).getBoundingClientRect().top + by < top - 1};
        });
        for (const {input, by, stuck} of measured) {
            input.style.setProperty("--beyond", `${by}px`);
            input.classList.toggle("long", by > 0);
            input.classList.toggle("stuck", stuck);
        }
    }

    /** Keeps the end in view, if it was: with room below the prompt, as a console has. */
    follow() {
        const {scroller} = this;
        if (!scroller) return;
        const spacer = /** @type {HTMLElement} */ (scroller.querySelector(":scope > .spacer"));
        const prompt = /** @type {HTMLElement} */ (spacer.previousElementSibling);
        spacer.style.height = `${Math.max(0, Math.round(scroller.clientHeight * RESERVE) - prompt.offsetHeight)}px`;
        if (this.follows) scroller.scrollTop = scroller.scrollHeight;
    }

    updated() {
        this.follow();
        const works = this.agent.state === "working" && this.isConnected;
        if (works && !this.ticking) this.ticking = window.setInterval(() => this.tick(), 1000);
        else if (!works && this.ticking) {
            clearInterval(this.ticking);
            this.ticking = 0;
        }
    }

    tick() {
        const turn = this.agent.turns.at(-1);
        if (turn) this.drawn.delete(turn);
        this.requestUpdate();
    }

    /** Folds or unfolds something, where it is. @param {object} what @param {Turn} turn */
    toggle(what, turn) {
        if (!this.unfolded.delete(what)) this.unfolded.add(what);
        this.drawn.delete(turn);
        this.follows = false;
        this.requestUpdate();
    }

    /**
     * What's drawn of a text, as long as that stays the same.
     * @param {object} key
     * @param {string} of
     * @param {() => HTMLElement} draw
     */
    once(key, of, draw) {
        let had = this.texts.get(key);
        if (had?.of !== of) this.texts.set(key, had = {of, el: draw()});
        return had.el;
    }

    /** @param {string} text */
    markdown(text) {
        return html`<div class="words">${markdown(text, (code, language) => html`<div class="code"><pre>${code}</pre><div class="does">
            ${this.beside && SHELL.test(language) ? html`<button type="button" title="Put it in the prompt, to run or not" @click=${() => this.beside?.toPrompt(code)}>${menuText("To prompt")}</button>` : nothing}
            <button type="button" @click=${() => navigator.clipboard.writeText(code)}>Copy</button>
        </div></div>`)}</div>`;
    }

    /** @param {About | null} about */
    subject(about) {
        if (!about) return nothing;
        const [line, ...more] = about.input.split("\n");
        return html`<span class="subject" title=${about.input}><code>${line}${more.length ? " …" : ""}</code>${about.exitCode ? html` exit ${about.exitCode}` : nothing}</span>`;
    }

    /** @param {number} [began] @param {number} [ended] */
    duration(began, ended = Date.now()) {
        return began ? html`<span class="duration" title="Duration">${formatDuration(ended - began)}</span>` : nothing;
    }

    /**
     * Some of the lines there are, and what shows the rest.
     * @template T
     * @param {T[]} lines
     * @param {boolean} open
     * @param {number} most
     */
    clip(lines, open, most) {
        return open || lines.length <= most + 1 ? {lines, more: 0} : {lines: lines.slice(0, most), more: lines.length - most};
    }

    /** @param {number} n @param {string} where @param {Did} did @param {Turn} turn */
    more(n, where, did, turn) {
        return n ? html`<button type="button" class="more" @click=${() => this.toggle(did, turn)}>${n.toLocaleString()} more lines ${where}</button>` : nothing;
    }

    /** @param {Did} did @param {Turn} turn */
    output(did, turn) {
        const text = outputOf(did);
        if (!text) return nothing;
        const {lines, more} = this.clip(text.split("\n").reverse(), this.unfolded.has(did), LINES.output);
        const el = this.once(did, `${more} ${text}`, () => {
            const el = document.createElement("div");
            for (const line of lines.reverse()) {
                appendLine([{text: line}], el, {});
                el.append("\n");
            }
            return el;
        });
        return html`<div class="cell stdout"><span class="gutter">${outputIcon}</span><div class="body">${this.more(more, "above", did, turn)}${el}</div></div>`;
    }

    /** @param {Did} did @param {Turn} turn */
    changes(did, turn) {
        return (did.call.content ?? []).filter((c) => c.type === "diff").map((c) => {
            const {lines, more} = this.clip(diffLines(c.oldText ?? "", c.newText), this.unfolded.has(did), LINES.change);
            return html`<div class="cell stdout"><span class="gutter">${outputIcon}</span><div class="body diff">
                ${lines.map((l) => html`<div class=${l.is}>${l.text}</div>`)}${this.more(more, "below", did, turn)}</div></div>`;
        });
    }

    /** What it asks to do, over its answers to that. @param {Did} did @param {Turn} turn */
    wants(did, turn) {
        const {options = [], call} = did;
        const verb = call.kind === "execute" ? "run this" : call.kind === "edit" ? "make this change" : "do this";
        // The likeliest is where the platform has it.
        const order = ["reject_always", "reject_once", "allow_always", "allow_once"];
        const sorted = options.toSorted((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind));
        const usual = sorted.findLast((o) => o.kind === "allow_once");
        if (platform === "windows") sorted.reverse();
        return html`<div class="wants" role="group" aria-label=${`${this.agent.name} asks to ${verb}`}>
            <span>${this.agent.name} asks to ${verb}</span>
            ${sorted.map((o) => html`<button type="button" class=${o === usual ? "usual" : ""} @click=${() => {
                did.answer?.(o.optionId);
                this.follows = true;
                this.focus();
            }}>${o.name}</button>`)}
        </div>`;
    }

    /** @param {Did} did @param {Turn} turn */
    did(did, turn) {
        const {call, options, exitCode, began, ended} = did;
        const looked = readOf(did, this.agent.readers);
        if (looked) return html`<div class="cell info did" title=${commandOf(did)}><span class="gutter"></span><div class="body">${
            "command" in looked ? html`Read from your shell: <code>${looked.command}</code>` : "Looked at what you ran in your shell"}</div></div>`;
        const command = commandOf(did);
        const title = call.title ?? "";
        const failed = call.status === "failed" || Boolean(exitCode);
        const changes = this.changes(did, turn);
        if (!command && !changes.length && !options) return html`<div class="cell info did"><span class="gutter"></span><div class="body">${title}${failed ? " (failed)" : ""}</div></div>`;
        const over = call.status === "completed" || call.status === "failed";
        const says = options ? textOf(did) : "";
        return html`<div class="command does ${failed ? "failed" : ""} ${over ? "" : "running"}" role="group" aria-label=${command || title}>
            <div class="cell input">
                <span class="gutter">${inputIcon}</span>
                <div class="body">${command ? this.once(call, command, () => highlighted(command)) : title}</div>
                <span class="markers">
                    ${failed ? html`<span class="exit failed" title=${exitCode ? `Exit status ${exitCode}` : nothing}>${exitCode || "Failed"}</span>`
                        : over ? html`<span class="exit ok" title=${command ? "Exit status 0" : "Done"}>✓</span>` : nothing}
                    ${options || !command ? nothing : this.duration(began, over ? ended : undefined)}
                </span>
            </div>
            ${says && says !== title ? html`<div class="cell"><span class="gutter"></span><div class="body">${this.markdown(says)}</div></div>` : nothing}
            ${changes}${this.output(did, turn)}
            ${options ? this.wants(did, turn) : nothing}
        </div>`;
    }

    /** @param {import("./agent-work.js").Shown} p @param {Turn} turn @returns {unknown} */
    shown(p, turn) {
        switch (p.is) {
            case "said": return html`<div class="cell stdout"><span class="gutter">${outputIcon}</span><div class="body">${this.markdown(p.text)}</div></div>`;
            case "note": return html`<div class="cell info"><span class="gutter"></span><div class="body">${p.text}</div></div>`;
            case "did": return this.did(p, turn);
            case "folded": {
                // By the first of them, as there come to be more.
                const [key] = p.parts;
                const open = this.unfolded.has(key);
                return html`<button type="button" class="fold" aria-expanded=${String(open)} @click=${() => this.toggle(key, turn)}>${inputIcon}${summary(p.parts, this.agent.readers)}</button>
                    ${open ? html`<div class="unfolded">${p.parts.map((q) => this.shown(q, turn))}</div>` : nothing}`;
            }
        }
    }

    /** @param {Turn} turn */
    turn(turn) {
        if (this.drawn.get(turn) === turn.version) return noChange;
        this.drawn.set(turn, turn.version);
        const {text, about, began, ended, over} = turn;
        return html`<div class="command turn ${over ? "" : "running"}">
            ${text || about ? html`<div class="cell input">
                <span class="gutter">${inputIcon}</span>
                <div class="body"><span class="question">${text}</span>${this.subject(about)}</div>
                <span class="markers">${this.duration(began, ended)}
                    ${over ? nothing : html`<button type="button" class="icon stop" title="Stop (Esc)" aria-label="Stop" @click=${this.stop}>${stopIcon}</button>`}
                </span>
            </div>` : nothing}
            ${outline(turn, this.agent.readers).map((p) => this.shown(p, turn))}
        </div>`;
    }

    /** What there is before anything's asked: the conversations there have been here. */
    start() {
        const {recent, dir, home} = this.agent;
        if (!recent.length) return nothing;
        const shown = this.lists ? recent : recent.slice(0, RECENT);
        return html`<div class="recent">
            <h3>Recent in ${shortDir(dir, home)}</h3>
            ${shown.map((past) => html`<button type="button" @click=${() => {
                this.follows = true;
                this.agent.open(past);
                this.focus();
            }} @keydown=${(/** @type {KeyboardEvent} */ e) => {
                if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
                e.preventDefault();
                this.step(e.key === "ArrowUp" ? -1 : 1);
            }}><span>${past.title || "Untitled"}</span>${past.updatedAt ? html`<span class="when">${ago(Date.now() - Date.parse(past.updatedAt))}</span>` : nothing}</button>`)}
            ${shown.length < recent.length ? html`<button type="button" class="all" @click=${() => {
                this.lists = true;
                this.requestUpdate();
            }}>${recent.length - shown.length} more…</button>` : nothing}
        </div>`;
    }

    hint() {
        const {agent, about} = this;
        if (agent.asks) return "Or tell it what to do instead";
        if (about) return EXPLAIN;
        if (agent.state === "working") return "Add something, for when it’s done";
        return "Ask, or tell it what to do";
    }

    prompt() {
        const {agent, about, beside} = this;
        const {modes, name} = agent;
        return html`<div class="cell current idle">
            <span class="gutter"><span class="dir">${name}</span>${inputIcon}</span>
            <div class="body">
                ${about ? html`<span class="chosen">${this.subject(about)}<button type="button" class="icon" title="Don’t ask about this command" aria-label="Don’t ask about this command" @click=${this.unabout}>${symbol("close")}</button></span>` : nothing}
                <textarea rows="1" aria-label="Ask the agent" placeholder=${this.hint()} autocapitalize="off" @keydown=${this.key} @focus=${() => agent.catchUp()} @input=${() => {
                    this.back = 0;
                    this.fit();
                    this.follow();
                }}></textarea>
                <span class="states">
                    ${modes && modes.availableModes.length > 1 ? html`<select aria-label="Mode" title=${modes.availableModes.find((m) => m.id === modes.currentModeId)?.description ?? "Mode"}
                        @change=${(/** @type {Event} */ e) => {
                            agent.setMode(/** @type {HTMLSelectElement} */ (e.target).value);
                            this.focus();
                        }}>${modes.availableModes.map((m) => html`<option value=${m.id} .selected=${m.id === modes.currentModeId}>${m.name}</option>`)}</select>` : nothing}
                    ${beside ? html`<button type="button" class="icon" title="Conversation" aria-label="Conversation" aria-haspopup="menu" @click=${(/** @type {MouseEvent} */ e) => {
                        const button = /** @type {HTMLElement} */ (e.currentTarget);
                        const {left, bottom} = button.getBoundingClientRect();
                        this.menu.button = button;
                        this.menu.showAt(left, bottom);
                    }}>${symbol("more")}</button>${this.menu}` : nothing}
                </span>
            </div>
        </div>`;
    }

    render() {
        const {agent} = this;
        const {state, turns, queue, problem, id} = agent;
        // Opening one takes a while; as does the first answer.
        const waits = state === "starting" && (queue.length || id) ? "Starting…"
            : state === "working" && !turns.at(-1)?.parts.length ? "Working…" : "";
        return html`<div class="cells" role="log" aria-label="Conversation" @scroll=${(/** @type {Event} */ e) => {
            const {scrollHeight, scrollTop, clientHeight} = /** @type {HTMLElement} */ (e.currentTarget);
            this.follows = scrollHeight - scrollTop - clientHeight < 8;
            this.stick();
        }} @mousedown=${this.pressed} @click=${this.clicked}>
            <div>${turns.map((t) => this.turn(t))}</div>
            ${turns.length || id ? nothing : this.start()}
            ${problem ? html`<div class="problem"><p>${problem}</p><button type="button" @click=${() => agent.connect()}>${menuText("Try again")}</button>
                ${id ? html`<button type="button" @click=${this.fresh}>${menuText("New conversation")}</button>` : nothing}</div>` : nothing}
            ${waits ? html`<div class="cell info waits"><span class="gutter">${ring}</span><div class="body">${waits}</div></div>` : nothing}
            ${queue.map((q) => html`<div class="command queued"><div class="cell input">
                <span class="gutter">${inputIcon}</span>
                <div class="body"><span class="question">${q.text}</span>${this.subject(q.about)}</div>
                <span class="markers"><button type="button" class="icon" title="Don’t ask this" aria-label="Don’t ask this" @click=${() => agent.unask(q)}>${symbol("close")}</button></span>
            </div></div>`)}
            ${this.prompt()}
            <div class="spacer" aria-hidden="true"></div>
        </div>`;
    }
}

customElements.define("rag-agent", AgentElement);
