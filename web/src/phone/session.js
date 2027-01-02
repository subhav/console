/**
 * <rag-session>: a session on a phone: the console, under what it runs and
 * Stop, and over the answers to what a program asks, and the keys a phone
 * lacks. It's one more client of the session, which stays as it is when the
 * phone goes: only its shell's exit ends it.
 */
import {LitElement, html, nothing} from "lit";
import {readFile} from "../app/app.js";
import {keepFocus} from "../ui/buttons.js";
import {Client} from "../console/client.js";
import {TIME, endedHow} from "../console/console.js";
import {showFile} from "../console/file-tab.js";
import {baseName} from "../console/session.js";
import {formatDuration} from "../console/time.js";
import {answersTo} from "./answers.js";
import {typeAsComposed} from "./composing.js";
import {PhoneConnection} from "./connection.js";
import {KeysElement} from "./keys.js";
import {IOS} from "./look.js";
import {showSheet} from "./sheet.js";

/** How long the answers can't be tapped after one is, in ms: a second tap would answer the next question. */
const ANSWERED = 500;

export class SessionElement extends LitElement {
    /**
     * @param {string | undefined} id undefined for a new one
     * @param {object} on
     * @param {(id: string) => void} on.shown told the session it shows
     * @param {() => void} on.back goes back to the list
     * @param {() => void} on.lost told that it couldn't connect
     * @param {(text: string) => void} on.note
     */
    constructor(id, on) {
        super();
        this.on = on;
        /** Whether it's one the phone started. */
        this.isNew = !id;
        /** @type {import("../app/app-protocol").Place} */
        this.place = {session: id};
        if (id) this.id = `session-${id}`;
        this.answered = false;

        this.conn = new PhoneConnection(() => this.place);
        const client = new Client(this.conn, {
            showing: (id) => {
                if (!id) return this.gone();
                this.place = {session: id};
                this.id = `session-${id}`;
                on.shown(id);
            },
            close: on.back,
            title: (parts) => (document.title = parts.join(" - ")),
            note: on.note,
            // Which a page can do only as the user taps.
            openURL: () => on.note("A program has a page to open: tap its link"),
            // Here: on the computer, no one may be there to see it.
            openFile: (uri) => {
                const win = window.open("", "_blank");
                if (win) showFile(win, uri, readFile(undefined, uri));
            },
        });
        this.client = client;
        const {session, view} = client;
        view.touch = true;
        view.scroller.reserve = 0;
        view.prompt.contentDOM.enterKeyHint = "go";
        view.addEventListener("click", (e) => this.tapped(e), true);
        if (!IOS) typeAsComposed(view, session);
        session.on("change", () => this.requestUpdate());
        this.conn.addEventListener("close", () => session.ended || on.lost());
        this.keys = new KeysElement((key, ctrl) => this.press(key, ctrl));
        this.woke = () => document.visibilityState === "visible" && this.conn.check(session);
        document.addEventListener("visibilitychange", this.woke);
        this.conn.connect();
    }

    createRenderRoot() {
        return this;
    }

    /** It has ended, elsewhere or while the phone was away. */
    gone() {
        this.conn.stop();
        this.on.note("The session has ended");
        this.on.back();
    }

    /** Leaves the session as it is; but one that was started here, and not used, ends. */
    leave() {
        document.removeEventListener("visibilitychange", this.woke);
        if (this.isNew && this.client.unused) this.conn.leave();
        else this.conn.close();
        this.client.dispose();
        this.remove();
    }

    /**
     * Presses a key where the user types, as if on a keyboard.
     * @param {string} key
     * @param {boolean} ctrlKey
     */
    press(key, ctrlKey) {
        const {view} = this.client;
        const field = /** @type {HTMLInputElement | HTMLTextAreaElement | null} */ (view.querySelector(".raw-input, .secret-input"));
        if (key === "Enter" && field?.form) return field.form.requestSubmit();
        // What it completes is in a list that needs the focus.
        if (key === "Tab" && !field) view.focusInput();
        (field ?? view.prompt.contentDOM).dispatchEvent(new KeyboardEvent("keydown", {key, ctrlKey, bubbles: true, cancelable: true}));
    }

    /**
     * A tap on a command shows what can be done with it; but not on a program
     * that reads keys, which is typed to there.
     * @param {MouseEvent} e
     */
    tapped(e) {
        const {session, view} = this.client;
        const target = /** @type {Element} */ (e.target);
        const el = target.closest(".command");
        if (!(el instanceof HTMLElement) || target.closest("a, button") || !getSelection()?.isCollapsed) return;
        const c = session.find(Number(el.dataset.id));
        if (!c || c === session.running && session.raw) return;
        e.stopPropagation();
        el.toggleAttribute("data-chosen", true);
        const detail = [c.done ? c.exitCode ? endedHow(c.exitCode) : "done" : "running",
            formatDuration((c.endedAt ?? Date.now()) - c.startedAt), baseName(session.short(c.dir)), TIME.format(c.startedAt)].filter(Boolean).join(" · ");
        const folded = c.output.collapsed;
        showSheet(c.input, detail, [
            ...session.running ? [] : [
                {text: "Run again", run: () => view.submit(c.input)},
                {text: "Edit in prompt", run: () => this.edit(c.input)},
            ],
            {text: "Copy command", run: () => this.copy(Promise.resolve({text: c.input, why: ""}), "Copied the command")},
            ...c.output.empty ? [] : [{text: "Copy output", run: () => this.copy(c.output.allText(), "Copied the output")}],
            ...c.output.foldable.length ? [{text: folded ? "Show output" : "Hide output", run: () => {
                c.output.toggleCollapsed();
                view.requestUpdate();
            }}] : [],
        ]).then(() => el.removeAttribute("data-chosen"));
    }

    /** @param {string} command in place of what's at the prompt */
    edit(command) {
        const {view} = this.client;
        const {length} = view.prompt.state.doc;
        view.prompt.dispatch({changes: {from: 0, to: length, insert: command}, selection: {anchor: command.length}});
        view.scroller.toEnd();
        view.focusInput();
    }

    /**
     * @param {Promise<{text: string, why: string}>} text why some of it isn't there, if it isn't
     * @param {string} note
     */
    copy(text, note) {
        // Written at once, though what it is comes later: only a tap may.
        const blob = text.then(({text}) => new Blob([text], {type: "text/plain"}));
        Promise.all([text, navigator.clipboard.write([new ClipboardItem({"text/plain": blob})])]).then(
            ([{why}]) => this.on.note(why ? `Copied the end of the output. ${why}` : note),
            () => this.on.note("Couldn't copy"));
    }

    /** What else can be done with the session. */
    more() {
        const {session, view} = this.client;
        const dir = session.short(session.dir);
        showSheet(dir && baseName(dir), [session.shellName, session.host].filter(Boolean).join(" · "), [
            {text: "Find…", run: () => view.finder.show()},
            ...session.ready && !session.running ? [{text: "End session", danger: true, run: () => void session.end()}] : [],
        ]);
    }

    render() {
        const {session, view} = this.client;
        const c = session.running;
        const command = c?.slow ? c.input : "";
        const where = session.where();
        const asked = session.prompting ? c?.output.promptText() ?? "" : "";
        return html`
            <header>
                <button class="back" aria-label="Sessions" @click=${this.on.back}></button>
                <div class="titles">
                    <div class="title ${command ? "input" : ""}">${command || (session.dir && baseName(session.short(session.dir))) || "Console"}</div>
                    <div class="detail" role="status">${session.state.is === "away" ? "Reconnecting…" : where || "Connecting…"}</div>
                </div>
                ${c?.slow ? html`<button class="stop" ?disabled=${c.stopping} @mousedown=${keepFocus} @click=${() => session.stop()}>Stop</button>` : nothing}
                <button class="more" aria-label="More" @click=${() => this.more()}></button>
            </header>
            ${view}
            ${this.renderAnswers(answersTo(asked))}
            ${this.keys}`;
    }

    /** @param {import("./answers.js").Answer[]} answers */
    renderAnswers(answers) {
        if (!answers.length) return nothing;
        return html`<div class="answers" role="group" aria-label="Answers">${answers.map(({text, send, usual}) => html`
            <button class=${usual ? "usual" : ""} ?disabled=${this.answered} @mousedown=${keepFocus} @click=${() => this.answer(send)}>${text}</button>`)}</div>`;
    }

    /** @param {string} text */
    answer(text) {
        this.client.session.line(text);
        this.answered = true;
        this.requestUpdate();
        setTimeout(() => {
            this.answered = false;
            this.requestUpdate();
        }, ANSWERED);
    }
}

customElements.define("rag-session", SessionElement);
