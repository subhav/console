/**
 * <rag-agent>: a conversation with a coding agent (agent.js), in a tab
 * (agent-tab.js), as a page to read: what's asked, on gray, and the answer
 * under it. What the agent did for it is a line between them, which unfolds to
 * commands as a console has them (agent-work.js). What it needs of the user is
 * in a box. The prompt follows, as in a console.
 *
 * @typedef {import("./agent-files.js").Attachment} Attachment
 * @typedef {import("./agent-conversation.js").Did} Did
 * @typedef {import("./agent-conversation.js").Turn} Turn
 */
import {LitElement, html, noChange, nothing} from "lit";
import {drawCounts, drawDiff, EditsElement} from "./agent-edits.js";
import {attach, isLong, sizeOf, urlOf} from "./agent-files.js";
import {answersOf, choiceOf} from "./agent-form.js";
import {codeLink, hrefLink} from "./agent-links.js";
import {commandOf, doing, edited, outline, outputOf, picturesOf, summary, textOf} from "./agent-work.js";
import {diffLines} from "./diff.js";
import {highlighted} from "./editor.js";
import {FileElement} from "./file-panel.js";
import {flatDropDown} from "./controls.js";
import {ChoiceList} from "./choices.js";
import {TextFinder} from "./text-finder.js";
import {inputIcon, outputIcon, ring, stopIcon, symbol, terminalIcon} from "./icons.js";
import {appendLine} from "./line.js";
import {fileLink, markdown} from "./markdown.js";
import {conventions, menuText} from "./platform.js";
import {locationURI, locations} from "./recognize.js";
import {RESERVE, beyond} from "./scroller.js";
import {shortDir} from "./session.js";
import {ago, formatDuration} from "./time.js";

/** How many conversations there have been are listed, till there's more asked for. */
const RECENT = 8;
/** How many lines of a command's output are shown, the last, till there's more asked for; and of a change, the first. */
const LINES = {output: 8, change: 24};
/** How many of the files that were changed are listed; all are in the panel. */
const FILES = 6;
/** How many of the pictures there were in what is folded are shown, the last. */
const PICTURES = 6;
/** How full the agent's memory is for that to be said: before, it's no matter. */
const FULL = 0.5;

const attachIcon = html`<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M13 7.5l-5 5a3.2 3.2 0 0 1-4.5-4.5l5.6-5.6a2.1 2.1 0 0 1 3 3L6.6 10.9a1 1 0 0 1-1.5-1.5L10 4.6" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
const fileIcon = html`<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M4 1.5h5.5l3 3v10H4zM9.5 1.5v3h3M6 8h4.5M6 10.5h4.5" fill="none" stroke="currentColor"/></svg>`;

export class AgentElement extends LitElement {
    /**
     * @param {import("./agent.js").Agent} agent
     * @param {object} tab what it's in
     * @param {(text: string) => void} tab.note says something, for a while
     * @param {(content: import("./panel.js").Content) => void} tab.beside shows something in a panel beside it
     * @param {(url: string) => void} tab.openURL opens a web page
     * @param {(past: import("./agent.js").Past) => void} tab.open shows a conversation there has been
     * @param {string[]} tab.settings the kinds of the agent's settings that are by the prompt
     * @param {() => import("./agent-files.js").TextFile | null} tab.shell the shell beside it, for the agent to read
     */
    constructor(agent, tab) {
        super();
        this.agent = agent;
        this.tab = tab;
        /** Whether it's on a touch screen, whose keyboard comes up with the focus: see ConsoleElement's. */
        this.touch = false;
        /** @type {Attachment[]} what goes with the next question */
        this.files = [];
        /** What of the shell beside it the user won't have the agent told: TextFile's text. */
        this.untold = "";
        /** Whether the end of the conversation stays in view. */
        this.follows = true;
        /** Whether all the conversations there have been are listed. */
        this.lists = false;
        /** @type {Set<object>} what the user has unfolded: what was done, by the first of it, and plans, by their turn */
        this.unfolded = new Set();
        /** @type {Set<object>} the things done whose output or change they want all of */
        this.whole = new Set();
        /** @type {WeakMap<Turn, number>} the versions of turns that are drawn */
        this.drawn = new WeakMap();
        /** @type {WeakMap<object, {of: string, el: HTMLElement}>} what's drawn once: commands' text, and their output */
        this.texts = new WeakMap();
        /** Which question the prompt has again, from the last back; 0: none. */
        this.back = 0;
        this.finder = new TextFinder(this, {
            within: () => this.scroller,
            texts: () => [...this.querySelectorAll(".turn > *")],
            left: () => (this.follows = false),
            done: () => this.focus(),
        });
        /** The commands of the agent's that go with what's typed. */
        this.commands = new ChoiceList(this, "agent-command", (c) => this.take(c));
        /** What was typed when the user would have none of them. */
        this.dismissed = "";
        /** Draws again as it works, for how long it has taken. */
        this.ticking = 0;
        this.redraw = () => this.requestUpdate();
        this.resized = new ResizeObserver(() => {
            for (const input of this.querySelectorAll(".stuck")) input.classList.remove("stuck"); // to be measured whole
            this.follow();
            this.stick();
        });
        this.resized.observe(this);
        this.addEventListener("dragover", this.dragged);
        this.addEventListener("dragleave", this.dragged);
        this.addEventListener("drop", this.dragged);
        agent.addEventListener("change", this.redraw);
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
        this.agent.leave();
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
        if (!this.touch && getSelection()?.isCollapsed && !/** @type {Element} */ (e.target).closest("a, button, select, textarea, input, label")) this.focus();
    }

    submit() {
        const {input, agent, files} = this;
        const text = input?.value.trim() ?? "";
        if (!text && !files.length) return;
        this.type("");
        this.files = [];
        this.follows = true;
        const {words} = this.choice ?? {};
        if (words && !files.length) agent.conversation.asks?.answer?.({[words.key]: text});
        else {
            const {shell} = this;
            // Once, as the agent remembers; and an agent's command is only that.
            agent.ask(text, shell && !this.told(shell) && !text.startsWith("/") ? [shell, ...files] : files);
        }
        this.requestUpdate();
    }

    /** The shell beside it, unless the user would rather not have the agent read it. */
    get shell() {
        const shell = this.tab.shell();
        return shell?.text === this.untold ? null : shell;
    }

    /** Whether the agent has been told of a shell in this conversation. @param {import("./agent-files.js").TextFile} shell */
    told({text}) {
        const {conversation: {turns}, queue} = this.agent;
        return [...turns, ...queue].some(({files}) => files.some((f) => "text" in f && f.text === text));
    }

    /** The one choice it waits for, if that's all it does. */
    get choice() {
        const form = this.agent.conversation.asks?.form;
        return form && choiceOf(form);
    }

    /** Files go with the next question. @param {Iterable<File>} files */
    async attach(files) {
        for (const file of files) {
            try {
                const a = await attach(file);
                if (!("text" in a) && !this.agent.can.see) throw new Error(`${this.agent.name} doesn’t take pictures.`);
                this.add(a);
            } catch (e) {
                this.tab.note(/** @type {Error} */ (e).message);
            }
        }
        this.focus();
    }

    /** @param {Attachment} a */
    add(a) {
        // Each by a name of its own, to tell them by.
        const [, name, type] = /^(.*?)(\.[^.]*)?$/s.exec(a.name) ?? [];
        for (let n = 2; this.files.some((f) => f.name === a.name); n++) a = {...a, name: `${name} ${n}${type ?? ""}`};
        this.files = [...this.files, a];
        this.follows = true;
        this.requestUpdate();
    }

    /** What's copied may be pictures; or as text, too long to have in among the question. @param {ClipboardEvent} e */
    pasted(e) {
        const data = e.clipboardData, text = data?.getData("text/plain") ?? "";
        if (!text && data?.files.length) this.attach([...data.files]);
        else if (isLong(text)) this.add({name: "Pasted text", text});
        else return;
        e.preventDefault();
    }

    /** Files may be let go of anywhere in it. @param {DragEvent} e */
    dragged(e) {
        const {dataTransfer: data, type} = e;
        if (!data?.types.includes("Files")) return;
        e.preventDefault(); // which would open them
        data.dropEffect = "copy";
        this.classList.toggle("dropping", type === "dragover");
        if (type === "drop") this.attach([...data.files]);
    }

    /** Puts something in the prompt, in place of what's there. @param {string} text */
    type(text) {
        const {input} = this;
        if (!input) return;
        input.value = text;
        this.typed();
    }

    /** What's in the prompt has changed. */
    typed() {
        this.back = 0;
        this.fit();
        this.commands.forget();
        this.requestUpdate(); // which lists the commands that go with it
    }

    /** The agent's commands whose names go with what's typed, if that's one being typed. */
    offered() {
        const text = this.input?.value ?? "", name = /^\/(\S*)$/.exec(text)?.[1].toLowerCase();
        if (name === undefined || text === this.dismissed) return [];
        const all = this.agent.commands.filter((c) => c.name.toLowerCase().includes(name));
        const first = (/** @type {{name: string}} */ c) => Number(!c.name.toLowerCase().startsWith(name));
        return all.sort((a, b) => first(a) - first(b)).map((c) => ({
            text: `/${c.name}`, under: c.about.split("\n")[0], detail: c.hint, id: c.name, run: () => {},
        }));
    }

    /** Has a command in the prompt; or asked, if nothing goes with it. @param {import("./choices.js").Choice} c @param {boolean} [ask] */
    take(c, ask = !c.detail) {
        this.type(`${c.text}${ask ? "" : " "}`);
        if (ask) this.submit();
        this.focus();
    }

    /** What keys do as commands are listed; whether they did. @param {string} key */
    choose(key) {
        const {commands, input} = this, {selected} = commands;
        if (!selected || !input) return false;
        if (key === "ArrowUp") commands.move(-1);
        else if (key === "ArrowDown") commands.move(1);
        else if (key === "Tab") this.take(selected, false);
        else if (key === "Enter" && input.value !== selected.text) this.take(selected);
        else if (key === "Escape") {
            this.dismissed = input.value;
            this.requestUpdate();
        } else return false;
        return true;
    }

    /** Has the prompt be as tall as what's in it, for a WebKit that doesn't by itself: before 26.2. */
    fit() {
        const {input} = this;
        if (!input || CSS.supports("field-sizing", "content")) return;
        input.style.height = "auto";
        input.style.height = `${input.scrollHeight}px`;
    }

    /** Stops what it's doing; what was still to be asked is the user's again. */
    stop() {
        const asked = this.agent.stop();
        const {input} = this;
        if (input && asked.length) this.type([...asked.map((q) => q.text), input.value].filter(Boolean).join("\n"));
        this.files = [...asked.flatMap((q) => q.files), ...this.files];
        this.requestUpdate();
        this.focus();
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.isComposing || e.ctrlKey || e.altKey || e.metaKey) return;
        const {input, agent} = this;
        if (!e.shiftKey && this.choose(e.key)) return e.preventDefault();
        if (e.key === "Enter" && !e.shiftKey) this.submit();
        else if (e.key === "Escape" && agent.state === "working") this.stop();
        else if ((e.key === "ArrowUp" || e.key === "ArrowDown") && !e.shiftKey && !input?.value.includes("\n")) {
            if (agent.conversation.turns.length) this.recall(e.key === "ArrowUp" ? 1 : -1);
            else this.step(e.key === "ArrowUp" ? -1 : 1);
        } else return;
        e.preventDefault();
    }

    /** An earlier question, or a later one, into the prompt; but not over what the user has typed there. @param {number} by */
    recall(by) {
        const asked = this.agent.conversation.turns.map((t) => t.text).filter(Boolean);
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

    /**
     * Marks the questions that have been scrolled past, whose start stays at the
     * top, as a line, as a console's commands do (scroller.js).
     */
    stick() {
        const top = this.scroller?.getBoundingClientRect().top ?? 0;
        const inputs = /** @type {HTMLElement[]} */ ([...this.querySelectorAll(".turn > .asked")]);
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
        if (!this.touch) for (const select of this.querySelectorAll("select")) flatDropDown(select);
        const works = this.agent.state === "working" && this.isConnected;
        if (works && !this.ticking) this.ticking = window.setInterval(this.redraw, 1000);
        else if (!works && this.ticking) {
            clearInterval(this.ticking);
            this.ticking = 0;
        }
    }

    /**
     * Folds or unfolds something, where it is.
     * @param {Set<object>} of
     * @param {object} what
     * @param {Turn} turn
     */
    toggle(of, what, turn) {
        if (!of.delete(what)) of.add(what);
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
        const {dir, home, conversation: {touched}} = this.agent, where = {dir, home, touched};
        return html`<div class="words">${markdown(text, {
            block: (code) => html`<div class="code"><pre>${code}</pre><div class="does">
                <button type="button" @click=${() => navigator.clipboard.writeText(code)}>Copy</button>
            </div></div>`,
            file: (href) => hrefLink(href, where),
            named: (code) => codeLink(code, where),
            words: (text) => {
                /** @type {unknown[]} */
                const drawn = [];
                let at = 0;
                for (const {start, end} of locations(text, where)) {
                    const place = text.slice(start, end), uri = codeLink(place, where);
                    if (!uri) continue;
                    drawn.push(text.slice(at, start), fileLink(uri, place));
                    at = end;
                }
                return [...drawn, text.slice(at)];
            },
        })}</div>`;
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
        return n ? html`<button type="button" class="more" @click=${() => this.toggle(this.whole, did, turn)}>${n.toLocaleString()} more lines ${where}</button>` : nothing;
    }

    /** @param {Did} did @param {Turn} turn */
    output(did, turn) {
        const text = outputOf(did);
        if (!text) return nothing;
        const {lines, more} = this.clip(text.split("\n").reverse(), this.whole.has(did), LINES.output);
        const el = this.once(did, `${more} ${text}`, () => {
            const el = document.createElement("div");
            for (const line of lines.reverse()) {
                appendLine([{text: line}], el, {dir: this.agent.dir});
                el.append("\n");
            }
            return el;
        });
        return html`<div class="cell stdout"><span class="gutter">${outputIcon}</span><div class="body">${this.more(more, "above", did, turn)}${el}</div></div>`;
    }

    /** @param {Did} did @param {Turn} turn */
    changes(did, turn) {
        return (did.call.content ?? []).filter((c) => c.type === "diff").map((c) => {
            const {lines, more} = this.clip(diffLines(c.oldText ?? "", c.newText), this.whole.has(did), LINES.change);
            return html`<div class="cell stdout"><span class="gutter">${outputIcon}</span><div class="body changes">${drawDiff(lines)}${this.more(more, "below", did, turn)}</div></div>`;
        });
    }

    /** Buttons to answer it with, the likeliest where the platform has it. @param {{text: string, usual?: boolean, run?: () => void}[]} all the likeliest last */
    answers(all) {
        return html`<div class="answers">${(conventions.actionFirst ? all.toReversed() : all).map(({text, usual, run}) =>
            html`<button type=${run ? "button" : "submit"} class=${usual ? "usual" : ""} @click=${run ?? nothing}>${menuText(text)}</button>`)}</div>`;
    }

    /** @param {Did} did @param {Parameters<NonNullable<Did["answer"]>>[0]} answer */
    answer(did, answer) {
        did.answer?.(answer);
        this.follows = true;
        this.focus();
    }

    /** What it waits for the user to allow, or answer. @param {Did} did @param {Turn} turn */
    asks(did, turn) {
        const {options = [], form, page, call} = did;
        const {name} = this.agent;
        if (form) return html`<div class="asks" role="group" aria-label=${`${name} asks`}><p class="who">${name} asks</p>${this.form(form, did)}</div>`;
        if (page) return html`<div class="asks" role="group" aria-label=${`${name} asks to open a page`}>
            <p class="who">${name} asks you to open a page</p>
            <p class="message">${page.message}</p><p class="address">${page.url}</p>
            ${this.answers([{text: "Skip", run: () => this.answer(did, null)}, ...isWeb(page.url) ? [{text: "Open page", usual: true, run: () => {
                this.tab.openURL(page.url);
                this.answer(did, "opened");
            }}] : []])}</div>`;
        const does = call.kind === "execute" ? "run this" : call.kind === "edit" ? "make this change" : "do this";
        const order = ["reject_always", "reject_once", "allow_always", "allow_once"];
        const sorted = options.toSorted((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind));
        const usual = sorted.findLast((o) => o.kind === "allow_once");
        const says = textOf(did);
        return html`<div class="asks" role="group" aria-label=${`${name} asks to ${does}`}>
            <p class="who">${name} asks to ${does}</p>
            ${this.did(did, turn)}
            ${says && says !== call.title ? this.markdown(says) : nothing}
            ${this.answers(sorted.map((o) => ({text: o.name, usual: o === usual, run: () => this.answer(did, o.optionId)})))}
        </div>`;
    }

    /** @param {import("./agent-form.js").Form} form @param {Did} did */
    form(form, did) {
        const one = choiceOf(form);
        const {fields, message} = form;
        const says = html`<p class="message">${message}</p>`;
        /** @param {{title: string, about?: string}} of */
        const about = ({title, about}) => html`<span class="title">${title}</span>${about ? html`<small>${about}</small>` : nothing}`;
        const skip = {text: "Skip", run: () => this.answer(did, null)};
        // Of the two, one's the question, and the other what it's on: which is up to the agent.
        if (one) return html`${one.choice.title === message ? nothing : html`<p class="heading">${one.choice.title}</p>`}${says}
            ${one.choice.choices.map((c) => html`<button type="button" class="choice" @click=${() => this.answer(did, {[one.choice.key]: c.value})}>${about(c)}</button>`)}
            ${this.answers([skip])}`;
        return html`<form @submit=${(/** @type {SubmitEvent} */ e) => {
            e.preventDefault();
            this.answer(did, answersOf(form, new FormData(/** @type {HTMLFormElement} */ (e.currentTarget))));
        }}>${says}${fields.map((f) => f.choices.length ? html`<fieldset><legend>${about(f)}</legend>
                ${f.choices.map((c) => html`<label class="choice"><input type=${f.is === "one" ? "radio" : "checkbox"} name=${f.key} value=${c.value}
                    ?required=${f.required && f.is === "one"} ?checked=${[f.usual].flat().includes(c.value)}><span>${about(c)}</span></label>`)}</fieldset>`
            : f.is === "yes" ? html`<label class="choice"><input type="checkbox" name=${f.key} ?checked=${f.usual}><span>${about(f)}</span></label>`
            : html`<label class="field">${about(f)}<input type=${f.is} step="any" name=${f.key} value=${f.usual ?? ""} ?required=${f.required}></label>`)}
            ${this.answers([skip, {text: "Answer", usual: true}])}</form>`;
    }

    /** Something it did, or asks to do. @param {Did} did @param {Turn} turn */
    did(did, turn) {
        const {call, exitCode, began, ended, answered} = did;
        const command = commandOf(did);
        const title = call.title ?? "";
        const failed = call.status === "failed" || Boolean(exitCode);
        const changes = this.changes(did, turn);
        const [at] = call.locations ?? [];
        const uri = at && locationURI(at.path, at.line ? String(at.line) : "", "", this.agent);
        if (!command && !changes.length) return html`<div class="cell info did"><span class="gutter"></span><div class="body">${uri ? fileLink(uri, title) : title}${failed ? " (failed)" : ""}${answered ? html`: <b>${answered}</b>` : nothing}${this.pictures(picturesOf(did))}</div></div>`;
        const over = call.status === "completed" || call.status === "failed";
        return html`<div class="command does ${failed ? "failed" : ""} ${over ? "" : "running"}" role="group" aria-label=${command || title}>
            <div class="cell input">
                <span class="gutter">${inputIcon}</span>
                <div class="body">${command ? this.once(call, command, () => highlighted(command)) : title}</div>
                <span class="markers">
                    ${failed ? html`<span class="exit failed" title=${exitCode ? `Exit status ${exitCode}` : nothing}>${exitCode || "Failed"}</span>`
                        : over ? html`<span class="exit ok" title=${command ? "Exit status 0" : "Done"}>✓</span>` : nothing}
                    ${did.answer || !command || !began ? nothing : html`<span class="duration" title="Duration">${formatDuration((over ? ended ?? Date.now() : Date.now()) - began)}</span>`}
                </span>
            </div>
            ${changes}${this.output(did, turn)}${this.pictures(picturesOf(did))}
        </div>`;
    }

    /** @param {import("./agent-work.js").Shown} p @param {Turn} turn @returns {unknown} */
    shown(p, turn) {
        switch (p.is) {
            case "said": return this.markdown(p.text);
            case "thought": return html`<div class="thought">${this.markdown(p.text)}</div>`;
            case "drew": return html`<div class="drew">${this.pictures(picturesOf(p))}</div>`;
            case "note": return html`<p class="note">${p.text}</p>`;
            case "did": return p.answer ? this.asks(p, turn) : this.did(p, turn);
            case "folded": {
                // By the first of them, as there come to be more.
                const [key] = p.parts;
                const open = this.unfolded.has(key);
                const {began, ended, over} = turn;
                const all = p.parts.flatMap(picturesOf), few = all.slice(-PICTURES);
                return html`<button type="button" class="fold" aria-expanded=${String(open)} @click=${() => this.toggle(this.unfolded, key, turn)}>${summary(p.parts)}${
                    over && began && ended ? ` · ${formatDuration(ended - began)}` : ""}${inputIcon}</button>
                    ${open ? html`<div class="unfolded">${p.parts.map((q) => this.shown(q, turn))}</div>`
                        : this.pictures(few, all.length > few.length ? html`<button type="button" class="more" @click=${() => this.toggle(this.unfolded, key, turn)}>${all.length - few.length} more</button>` : nothing)}`;
            }
        }
    }

    /** Pictures of the agent's, each to see in full in the panel. @param {import("./agent-files.js").Picture[]} all @param {unknown} [more] */
    pictures(all, more = nothing) {
        return all.length ? html`<div class="pictures">${all.map((p) => html`<button type="button" title=${p.name} aria-label=${p.name} @click=${() => this.open(p)}><img alt="" src=${urlOf(p)}></button>`)}${more}</div>` : nothing;
    }

    /** Files that go, or went, with a question. @param {Attachment[]} files @param {(a: Attachment) => void} [drop] leaves one out */
    attached(files, drop) {
        return files.length ? html`<div class="files">${files.map((a) => html`<span class="file">
            <button type="button" title=${a.name} @click=${() => this.open(a)}>${"text" in a ? a.shell ? terminalIcon : fileIcon : html`<img alt="" src=${urlOf(a)}>`}<span class="name">${a.name}</span><small>${sizeOf(a)}</small></button>
            ${drop ? html`<button type="button" class="icon" title="Remove" aria-label=${`Remove ${a.name}`} @click=${() => drop(a)}>${symbol("close")}</button>` : nothing}
        </span>`)}</div>` : nothing;
    }

    /** Shows what's in a file, in the panel. @param {Attachment} a */
    open(a) {
        if ("text" in a) return this.tab.beside(new FileElement(`file:///${encodeURIComponent(a.name)}`, Promise.resolve({text: a.text})));
        const image = Object.assign(new Image(), {src: urlOf(a), alt: a.name});
        const el = Object.assign(document.createElement("div"), {className: "picture", heading: a.name, tabIndex: -1});
        el.append(image);
        this.tab.beside(el);
    }

    /** What it changed, to review. @param {Turn} turn */
    edited(turn) {
        const files = edited(turn);
        if (!files.length) return nothing;
        const short = (/** @type {string} */ path) => path.startsWith(`${this.agent.dir}/`) ? path.slice(this.agent.dir.length + 1) : shortDir(path, this.agent.home);
        const review = (/** @type {string} */ path) => {
            const el = new EditsElement(files, short);
            this.tab.beside(el);
            el.show(path);
        };
        const {lines: shown, more} = this.clip(files, false, FILES);
        const all = files.reduce((sum, f) => ({added: sum.added + f.added, removed: sum.removed + f.removed}), {added: 0, removed: 0});
        return html`<div class="edited" role="group" aria-label="Changes">
            <div class="head"><b>${files.length} ${files.length === 1 ? "file" : "files"} changed</b>${drawCounts(all)}<button type="button" class="review" @click=${() => review(files[0].path)}>Review</button></div>
            ${shown.map((f) => html`<button type="button" title=${f.path} @click=${() => review(f.path)}><span class="path">${short(f.path)}</span>${drawCounts(f)}</button>`)}
            ${more ? html`<button type="button" @click=${() => review(files[shown.length].path)}>${more} more…</button>` : nothing}
        </div>`;
    }

    /** @param {Turn} turn */
    turn(turn) {
        if (this.drawn.get(turn) === turn.version) return noChange;
        this.drawn.set(turn, turn.version);
        const {text, files, over} = turn;
        return html`<div class="turn ${over ? "" : "running"}">
            ${text || files.length ? html`<div class="asked">${text ? html`<div class="question">${text}</div>` : nothing}${this.attached(files)}</div>` : nothing}
            ${outline(turn).map((p) => this.shown(p, turn))}
            ${over ? this.edited(turn) : nothing}
        </div>`;
    }

    /** What it's doing, and for how long it has been; and what's left of its plan, if it's asked to say. */
    working() {
        const {agent} = this;
        const {state, conversation: {turns}, queue, id} = agent;
        if (agent.away) return html`<div class="working" role="status">${ring}<span class="what">Reconnecting…</span></div>`;
        // Opening one takes a while.
        if (state === "starting" && (queue.length || id)) return html`<div class="working" role="status">${ring}<span class="what">Starting…</span></div>`;
        const turn = turns.at(-1);
        if (state !== "working" || !turn || agent.conversation.asks) return nothing;
        const {plan, began = Date.now()} = turn;
        const open = this.unfolded.has(turn);
        const what = doing(turn);
        return html`<div class="working">${ring}
                ${plan?.length ? html`<button type="button" class="what" aria-expanded=${String(open)} @click=${() => this.toggle(this.unfolded, turn, turn)}><span>${what}</span>${inputIcon}</button>` : html`<span class="what" title=${what}>${what}</span>`}
                <span class="duration">${formatDuration(Date.now() - began)}</span>
                <button type="button" class="icon stop" title="Stop (Esc)" aria-label="Stop" @click=${this.stop}>${stopIcon}</button>
            </div>
            ${plan && open ? html`<ol class="plan">${plan.map((s) => html`<li class=${s.status}>${s.content}</li>`)}</ol>` : nothing}`;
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
                this.tab.open(past);
                this.focus();
            }} @keydown=${(/** @type {KeyboardEvent} */ e) => {
                if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
                e.preventDefault();
                this.step(e.key === "ArrowUp" ? -1 : 1);
            }}><span>${past.title || "Untitled"}</span>${past.updatedAt ? html`<span class="when">${ago(Date.parse(past.updatedAt))}</span>` : nothing}</button>`)}
            ${shown.length < recent.length ? html`<button type="button" class="all" @click=${() => {
                this.lists = true;
                this.requestUpdate();
            }}>${recent.length - shown.length} more…</button>` : nothing}
        </div>`;
    }

    hint() {
        const {agent} = this;
        if (this.choice?.words) return "Or answer in your own words";
        if (agent.conversation.asks) return "Or tell it what to do instead";
        if (agent.state === "working") return "Add something, for when it’s done";
        return "Ask, or tell it what to do";
    }

    prompt() {
        const {agent} = this;
        const {name, conversation: {context}} = agent;
        this.commands.list(this.offered());
        const lists = this.commands.shown.length > 0;
        const {shell} = this;
        return html`<div class="cell current idle">
            <span class="gutter"><span class="dir">${name}</span>${inputIcon}</span>
            <div class="body">
                ${shell ? html`<div class="reads" title="The agent can read what’s run in the shell beside it">${this.attached([shell], this.told(shell) ? undefined : () => {
                    this.untold = shell.text;
                    this.requestUpdate();
                    this.focus();
                })}</div>` : nothing}
                ${this.attached(this.files, (a) => {
                    this.files = this.files.filter((f) => f !== a);
                    this.requestUpdate();
                    this.focus();
                })}
                <textarea rows="1" aria-label="Ask the agent" placeholder=${this.hint()} autocapitalize="off" enterkeyhint="send"
                    aria-controls=${lists ? "agent-commands" : nothing} aria-activedescendant=${this.commands.active} @keydown=${this.key} @paste=${this.pasted} @focus=${() => agent.catchUp()} @input=${() => {
                    this.dismissed = "";
                    this.typed();
                }}></textarea>
                <span class="states">
                    ${agent.settings.filter((s) => this.tab.settings.includes(s.kind ?? "") && s.choices.length > 1).map((s) => html`<select aria-label=${s.name}
                        title=${[s.name, s.choices.find((c) => c.value === s.value)?.about].filter(Boolean).join(": ")}
                        @change=${(/** @type {Event} */ e) => {
                            agent.set(s.id, /** @type {HTMLSelectElement} */ (e.target).value);
                            this.focus();
                        }}>${s.choices.map((c) => html`<option value=${c.value} .selected=${c.value === s.value}>${c.name}</option>`)}</select>`)}
                    ${context.full >= FULL ? html`<span title=${`Context: ${context.about}`}>${Math.round(context.full * 100)}%</span>` : nothing}
                    <input type="file" multiple hidden @change=${(/** @type {Event} */ e) => {
                        const input = /** @type {HTMLInputElement} */ (e.target);
                        this.attach([...input.files ?? []]);
                        input.value = ""; // so that the same can be chosen again
                    }}>
                    <button type="button" class="icon" title="Attach files" aria-label="Attach files" @click=${(/** @type {MouseEvent} */ e) =>
                        /** @type {HTMLInputElement} */ (/** @type {HTMLElement} */ (e.currentTarget).previousElementSibling).click()}>${attachIcon}</button>
                </span>
                ${lists ? html`<div class="offered" id="agent-commands" role="listbox" aria-label="Commands">${this.commands.rows()}</div>` : nothing}
            </div>
        </div>`;
    }

    render() {
        const {agent} = this;
        const {conversation: {turns}, queue, problem, id} = agent;
        return html`${this.finder.render()}<div class="cells" role="log" aria-label="Conversation" @scroll=${(/** @type {Event} */ e) => {
            const {scrollHeight, scrollTop, clientHeight} = /** @type {HTMLElement} */ (e.currentTarget);
            this.follows = scrollHeight - scrollTop - clientHeight < 8;
            this.stick();
        }} @mousedown=${this.pressed} @click=${this.clicked}>
            <div>${turns.map((t) => this.turn(t))}</div>
            ${turns.length || id ? nothing : this.start()}
            ${problem ? html`<div class="problem"><p>${problem}</p><button type="button" @click=${() => agent.connect()}>${menuText("Try again")}</button>
                ${id ? html`<button type="button" @click=${this.fresh}>${menuText("New conversation")}</button>` : nothing}</div>` : nothing}
            ${this.working()}
            ${queue.map((q) => html`<div class="asked queued"><div><div class="question">${q.text}</div>${this.attached(q.files)}</div>
                <button type="button" class="icon" title="Don’t ask this" aria-label="Don’t ask this" @click=${() => agent.unask(q)}>${symbol("close")}</button></div>`)}
            ${this.prompt()}
            <div class="spacer" aria-hidden="true"></div>
        </div>`;
    }
}

/** Whether an address is a web page's: nothing else is opened. @param {string} url */
const isWeb = (url) => /^https?:\/\//i.test(url);

customElements.define("rag-agent", AgentElement);
