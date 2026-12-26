/**
 * A tab with a console, connected to a session of its own. Not in front, it
 * stays as it is: the size its programs draw at, and where it's scrolled to.
 */
import {NEW, agentURL, beside, openFile, readFile} from "./app.js";
import {Agent} from "./agent.js";
import {AgentTab} from "./agent-tab.js";
import {Client} from "./client.js";
import {confirmProgram} from "./confirm.js";
import {Connection} from "./connection.js";
import {clickOpens, fileAt, positioned} from "./opening.js";
import {MenuElement} from "./menu.js";
import {baseName} from "./session.js";
import {Tab} from "./tab.js";
import {VariablesElement} from "./variables.js";

/** @typedef {import("./app.js").Place} Place */

export class ConsoleTab extends Tab {
    /**
     * @param {Place} place where its session is, or starts
     * @param {import("./page.js").Page} owner
     */
    constructor(place, owner) {
        super(place, owner);
        /** @type {import("./session.js").Command<any> | undefined} the command it last saw running for a while */
        this.ran = undefined;
        /** @type {import("./agent-view.js").AgentElement | null} the conversation, once there is one, in the panel or not */
        this.agent = null;

        const conn = new Connection(() => this.place);
        this.conn = conn;
        const client = new Client(conn, {
            showing: (session) => {
                this.at({session});
                owner.changed();
            },
            close: () => owner.ended(this),
            title: (parts) => {
                this.title = [...parts, "Raggedy Console"].join(" - ");
                owner.changed();
            },
            note: (text) => owner.toast.show(text),
            openURL: (url) => void this.openURL(url),
            openFile: (uri) => this.openFile(uri),
        });
        this.client = client;
        this.session = client.session;
        this.view = client.view;
        this.view.connectingTo = place.to ?? "";
        /** @type {import("./agent.js").About | null} the command that askMenu is of */
        this.about = null;
        this.askMenu = new MenuElement(() => this.askItems());
        this.view.askAbout = (c, button) => this.askAbout(c, button);
        this.el.append(this.view, this.askMenu);

        this.session.on("change", () => this.sessionChanged());
        this.view.addEventListener("selected", () => owner.changed());
        this.view.addEventListener("palette", () => owner.showPalette());
        this.view.addEventListener("newwindow", () => owner.act("newWindow"));
        // A shell, where others may be waiting, or one left to wait: the
        // sessions button says how many do; and a new tab may have another shell.
        conn.addEventListener("update", (e) => {
            const u = /** @type {CustomEvent<import("./protocol").Update>} */ (e).detail;
            if (u.type === "hello" || u.type === "gone") owner.places.refresh();
        });
    }

    connect() {
        this.conn.connect();
    }

    focus() {
        this.view.focusInput();
    }

    get dir() {
        return this.session.dir;
    }

    get home() {
        return this.session.home;
    }

    get host() {
        return this.session.host;
    }

    get id() {
        return this.session.id;
    }

    /** The folder, and what's there: the shell, or what has run in it for a while. */
    get label() {
        const {session} = this;
        const program = session.running?.slow ? session.foreground : session.shellName;
        return [this.folder, program].filter(Boolean).join(" - ");
    }

    get description() {
        const {session} = this;
        const running = session.running?.slow ? session.running.input : "";
        return [session.where(), running, session.shellName].filter(Boolean).join("\n");
    }

    /** @returns {import("./tab-strip.js").TabLike["state"]} */
    get state() {
        const {session} = this;
        const c = session.running;
        if (c?.slow && session.prompting) return "asking";
        // One that reads keys, or lines in an editor of its own, waits for
        // the user more than it works: vim, a REPL.
        if (c?.slow && !session.raw && !session.mode.lineEditor) return "busy";
        return this.unseen;
    }

    get program() {
        return this.session.shellName;
    }

    get reach() {
        const {is} = this.session.state;
        // Here, a shell starts at once.
        return is === "away" || is === "starting" && this.owner.places.remote ? "busy" : is === "lost" ? "lost" : "";
    }

    get why() {
        return this.session.why;
    }

    get problem() {
        const {state} = this.session;
        return state.is === "starting" ? state.problem ?? "" : "";
    }

    get shown() {
        return [...this.client.modes.map((text) => ({text})), ...this.session.status];
    }

    get running() {
        return Boolean(this.session.running);
    }

    stop() {
        this.session.stop();
    }

    get unused() {
        return !this.session.id || this.session.ended || this.client.unused;
    }

    get movable() {
        return Boolean(this.session.id);
    }

    get recentDirs() {
        const {session} = this;
        return [...session.commandList.map((c) => c.dir).reverse(), session.home];
    }

    /** @param {string} typed */
    folders(typed) {
        return this.session.folders(typed);
    }

    /** @param {string} path */
    goTo(path) {
        const {session, owner: {toast}} = this;
        if (!session.ready) toast.show("There's no shell here to go to a folder");
        else if (session.running) toast.show("The folder can't change while a command runs");
        else session.goTo(path);
    }

    /** @param {() => void} change @param {number} [y] */
    steady(change, y) {
        this.view.scroller.steady(change, y);
    }

    /** @param {number} by @param {number} y */
    magnify(by, y) {
        this.view.scroller.magnify(by, y);
    }

    sessionChanged() {
        const c = this.session.running;
        if (c?.slow) this.ran = c;
        else if (this.ran?.done) {
            if (!this.front) this.unseen = this.ran.exitCode ? "failed" : "done";
            this.ran = undefined;
        }
        this.owner.changed();
    }

    /**
     * @param {string} uri a file:// link in its output
     * @param {import("./opening.js").Opener} [opener] if not what a click does
     */
    async openFile(uri, opener = clickOpens(this.session, uri)) {
        const {owner, place: {host}} = this;
        if (opener === "panel") return owner.showFile(this, uri, readFile(host, uri));
        const {path, line, col} = fileAt(uri);
        owner.toast.show(`Opening ${positioned({path: baseName(path.replace(/(?<=.)\/$/, "")), line, col})}…`);
        const link = {uri, editor: opener === "editor"};
        try {
            const program = await openFile(host, link);
            if (!program) return;
            owner.toast.hide(); // it said it's opening
            if (await confirmProgram(program)) await openFile(host, {...link, program: true});
        } catch (e) {
            owner.toast.show(e instanceof Error ? e.message : String(e));
        }
    }

    /** @param {boolean} front */
    setFront(front) {
        super.setFront(front);
        if (front) this.view.finder.highlight();
    }

    get variables() {
        return this.panel?.contents.find((c) => c instanceof VariablesElement);
    }

    toggleVariables() {
        if (this.variables) this.panel?.take(this.variables);
        else this.openPanel(new VariablesElement(this.session), true);
    }

    get agentShown() {
        return Boolean(this.agent && this.panel?.contents.includes(this.agent));
    }

    toggleAgent() {
        if (this.agent && this.agentShown) this.panel?.take(this.agent);
        else this.showAgent();
    }

    /** Shows the conversation with the agent beside the shell, which starts if there's none. */
    async showAgent() {
        const {AgentElement} = await import("./agent-view.js");
        if (!this.agent) {
            const agent = new Agent((dir) => agentURL(this.place, dir), this.dir);
            this.agent = new AgentElement(agent, {
                toPrompt: (command) => this.view.offer(command),
                reader: () => this.session.reader,
                toTab: (id) => {
                    this.dropAgent();
                    this.owner.open(beside(this.place, {dir: agent.dir, agent: id}));
                },
            });
            agent.connect();
        } else if (this.agent.agent.unused && this.agent.agent.dir !== this.dir) this.agent.agent.goTo(this.dir);
        this.openPanel(this.agent, true);
        return this.agent;
    }

    dropAgent() {
        if (!this.agent) return;
        if (this.agentShown) this.panel?.take(this.agent);
        this.agent.dispose();
        this.agent = null;
    }

    /**
     * Lists who can be asked about a command.
     * @param {import("./session.js").Command<import("./output.js").OutputView>} c
     * @param {HTMLElement} button
     */
    async askAbout(c, button) {
        const {text} = await c.output.allText();
        this.about = {id: c.id, input: c.input, dir: c.dir, exitCode: c.exitCode, output: text, reader: this.session.reader};
        const {left, bottom} = button.getBoundingClientRect();
        this.askMenu.button = button;
        this.askMenu.showAt(left, bottom);
    }

    /**
     * A new agent, beside the shell, or if there's a conversation there, in a
     * tab (a browser's has only the one place); those there are; or one that
     * isn't here, by a reference to paste.
     * @returns {(import("./menu.js").MenuItem | null)[]}
     */
    askItems() {
        const {about, agent, owner, session} = this;
        if (!about) return [];
        const used = agent && !agent.agent.unused;
        return [
            {text: "Ask a new agent", run: async () => {
                if (used && owner.win.app) {
                    const tab = owner.add(beside(this.place, {dir: about.dir, agent: NEW}));
                    owner.show(tab);
                    if (tab instanceof AgentTab) tab.ask(about);
                } else {
                    if (used) agent.fresh();
                    (await this.showAgent()).ask(about);
                }
            }},
            ...used ? [{text: `Ask “${agent.agent.called}”`, run: async () => (await this.showAgent()).ask(about)}] : [],
            ...owner.tabs.filter((tab) => tab instanceof AgentTab).filter((tab) => !tab.agent.unused).map((tab) => ({text: `Ask “${tab.agent.called}”`, run: () => {
                owner.show(tab);
                tab.ask(about);
            }})),
            null,
            {text: "Copy for an agent", disabled: !session.log, run: () => this.view.copyReference(session.find(about.id ?? 0))},
        ];
    }

    /** It's gone; its session is left, and ends soon unless something attaches to it. */
    dispose() {
        this.dropAgent();
        this.conn.leave();
        this.client.dispose();
        super.dispose();
    }
}
