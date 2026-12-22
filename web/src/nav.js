/**
 * <rag-nav>: the bar about the tab in front, under the tabs, or in the
 * window's title bar with them under it, as the platform's style sheet has
 * it: back, forward and home, through its folders; its address; and the
 * window's menu.
 *
 * The address is the machine, if it's another, and the folder commands run
 * in, which is a box to type another in: going there runs no command. It
 * offers where one may go: the folders what's typed may go on to, or if it's
 * empty, or from its chevron, those the shell has been in; and after them,
 * the other sessions and hosts (places.js). At its end is the shell's state
 * worth showing (the repo's branch, say).
 *
 * @typedef {import("./picker.js").Choice} Choice
 */
import {LitElement, html, nothing} from "lit";
import {symbol} from "./icons.js";
import {keyFor} from "./keymap.js";
import {matching} from "./picker.js";
import {tip} from "./platform.js";
import {moveBy, windowButtons} from "./title-bar.js";
import {keepFocus} from "./toast.js";

/** How many of the folders the shell has been in are offered. */
const RECENT = 6;

const canvas = document.createElement("canvas").getContext("2d");

export class NavElement extends LitElement {
    /**
     * @param {import("./menu.js").MenuElement} menu the window's
     * @param {object} on
     * @param {() => void} on.palette other sessions and hosts, with no shell here
     * @param {(host: string, dir: string) => void} on.goToHost a folder on
     *     another machine: "devbox:~/src"
     * @param {() => void} on.newTab
     * @param {(text: string) => void} on.note
     * @param {import("./window.js").Frame} [frame] if the page draws the title bar
     */
    constructor(menu, on, frame) {
        super();
        this.menu = menu;
        this.on = on;
        this.frame = frame;
        moveBy(this, frame);
        /** @type {import("./client.js").Client | null} the console in front */
        this.client = null;
        /** @type {import("./places.js").Places | null} where one can go from it */
        this.places = null;
        /** Whether the address is being typed. */
        this.editing = false;
        /** Whether the press on the box is what began that: its click selects all. */
        this.clicked = false;
        /** @type {string[] | null} the folders offered, or null if the list's closed */
        this.folders = null;
        /** What they were offered for. */
        this.typedText = "";
        /** @type {Choice[]} all the list has, in order */
        this.shown = [];
        /** Which of them is selected, or -1. */
        this.at = -1;
        /** What asked for the folders offered last. */
        this.asked = 0;
        this.fitted = new ResizeObserver(() => this.fit());
    }

    // Render into light DOM so app.css applies directly.
    createRenderRoot() {
        return this;
    }

    get input() {
        return /** @type {HTMLInputElement} */ (this.querySelector("input"));
    }

    get session() {
        return /** @type {import("./client.js").Client} */ (this.client).session;
    }

    firstUpdated() {
        this.menu.under(/** @type {HTMLElement} */ (this.querySelector(".more")));
        this.fitted.observe(this.input);
    }

    /** Lists what's offered; what's selected stays so as more comes. */
    willUpdate() {
        const was = this.shown[this.at];
        const {folders, typedText: typed} = this;
        const group = typed ? "Folders" : "Recent folders";
        this.shown = !folders ? [] : [
            ...folders.map((f) => ({group, text: f, run: () => this.go(f)})),
            ...matching(this.places?.elsewhere() ?? [], typed).filter((c) => c.run || !typed),
        ];
        this.at = was ? this.shown.findIndex((c) => c.group === was.group && c.text === was.text && c.detail === was.detail) : -1;
    }

    updated() {
        this.fit();
        this.querySelector("[aria-selected=true]")?.scrollIntoView({block: "nearest"});
    }

    /** The folder, home as ~. */
    get path() {
        return this.session.short(this.session.dir);
    }

    /**
     * Shows the path, unless it's being edited: what's cut, if it doesn't
     * fit, is from its middle, as where it ends says the most.
     */
    fit() {
        const {input, path} = this;
        if (this.editing || !canvas) return;
        const style = getComputedStyle(input);
        canvas.font = `${style.fontSize} ${style.fontFamily}`;
        const room = input.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
        const fits = (/** @type {string} */ s) => canvas.measureText(s).width <= room;
        const parts = path.split("/");
        let shown = path;
        for (let i = 2; i < parts.length && !fits(shown); i++) shown = [parts[0], "…", ...parts.slice(i)].join("/");
        if (input.value !== shown) input.value = shown;
    }

    /** Edits the address, all of it selected. */
    edit() {
        this.input.focus();
        this.input.select();
    }

    focused() {
        if (this.editing) return;
        this.editing = true;
        this.input.value = this.path;
        this.requestUpdate();
    }

    blurred() {
        // The page's losing the focus isn't leaving the box.
        if (document.activeElement === this.input) return;
        this.editing = false;
        this.close();
    }

    /** Done with the address: back to where commands are typed. */
    leave() {
        this.client?.view.focusInput();
        this.input.blur(); // if there's nowhere to
    }

    close() {
        this.asked++;
        this.folders = null;
        this.at = -1;
        this.requestUpdate();
    }

    /** @param {string[]} folders @param {string} [typed] what they're for */
    offer(folders, typed = "") {
        if (!this.folders) this.places?.list();
        this.folders = folders;
        this.typedText = typed;
        this.requestUpdate();
    }

    /** The folders the shell has been in, the last first. */
    recent() {
        const {session} = this;
        const dirs = session.commandList.map((c) => c.dir).reverse();
        return [...new Set([...dirs, session.home])].filter((d) => d && d !== session.dir).slice(0, RECENT).map((d) => session.short(d));
    }

    /** Offers what the text typed so far may go on to. */
    async typed() {
        const text = this.input.value;
        const asked = ++this.asked;
        this.at = -1; // now: one may be selected before the folders come
        this.requestUpdate();
        if (!text) return this.offer(this.recent());
        const folders = await this.session.folders(text);
        if (asked === this.asked) this.offer(folders.filter((f) => f !== text), text);
    }

    /** Shows all there is to go to, or puts it away. @param {MouseEvent} e */
    toggle(e) {
        e.preventDefault();
        if (this.folders) return this.close();
        this.edit();
        this.asked++;
        this.offer(this.recent());
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.isComposing || e.ctrlKey || e.metaKey || e.altKey) return;
        const {shown} = this;
        if (e.key === "Enter") {
            const chosen = shown[this.at];
            if (chosen) this.choose(chosen);
            else this.go(this.input.value);
        } else if (e.key === "Escape") {
            if (this.folders) this.close();
            else this.leave();
        } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            if (!this.folders) this.offer(this.recent());
            else this.step(e.key === "ArrowDown" ? 1 : -1);
        } else if (e.key === "Tab" && !e.shiftKey && this.folders?.length && this.input.value) {
            // As a shell completes: the one selected, or all they have in common.
            const chosen = this.folders[this.at] ?? (this.folders.length === 1 ? this.folders[0] : "");
            this.input.value = chosen ? `${chosen}/` : common(this.folders, this.input.value);
            this.typed();
        } else return;
        e.preventDefault();
    }

    /** Selects the next, or the one before; past either end, what's typed. @param {number} by */
    step(by) {
        const n = this.shown.length + 1;
        do this.at = (this.at + 1 + by + n) % n - 1;
        while (this.at >= 0 && !this.shown[this.at].run);
        this.requestUpdate();
    }

    /** @param {Choice} choice */
    choose(choice) {
        if (!choice.run) return;
        this.leave();
        choice.run();
    }

    /**
     * Goes to a folder, as typed; or with a host in front, there.
     * @param {string} text
     */
    go(text) {
        text = text.trim();
        this.leave();
        const at = /^([^\s/:~-][^\s/:]*):(.*)$/.exec(text);
        if (at) return this.on.goToHost(at[1], at[2] === "~" ? "" : at[2]);
        if (!text || text === this.path) return;
        this.move(() => this.session.goTo(text.length > 1 ? text.replace(/\/+$/, "") || "/" : text));
    }

    /** @param {() => void} go */
    move(go) {
        if (this.session.running) this.on.note("The folder can't change while a command runs");
        else go();
    }

    /** @param {string} name @param {Parameters<typeof symbol>[0]} icon @param {boolean} on @param {() => void} run @param {string} [key] */
    tool(name, icon, on, run, key) {
        return html`<button type="button" class="tool" title=${tip(name, key)} aria-label=${name} ?disabled=${!on}
            @mousedown=${keepFocus} @click=${run}>${symbol(icon)}</button>`;
    }

    render() {
        const {client} = this;
        if (!client) return nothing;
        const s = client.session;
        const idle = s.connected && !s.running && !s.ended;
        const problem = s.shellName && !s.connected && !s.ended ? "Disconnected" : "";
        const detached = this.places?.detached;
        const noShell = !s.shellName || s.ended;
        const host = [s.host, detached ? `${detached} detached` : ""].filter(Boolean).join(" · ");
        return html`
            ${windowButtons(this.frame, "left")}
            ${this.tool("Back", "back", idle && s.back, () => s.move(true), keyFor("previousDir"))}
            ${this.tool("Forward", "forward", idle && s.forward, () => s.move(false), keyFor("nextDir"))}
            ${this.tool("Home", "home", idle && s.dir !== s.home, () => s.goTo("~"))}
            <button type="button" class="tool new" title=${tip("New tab", keyFor("newTab"))} aria-label="New tab"
                @mousedown=${keepFocus} @click=${() => this.on.newTab()}>${symbol("new-tab")}</button>
            <div class="address ${this.editing ? "editing" : ""}">
                <button type="button" class="host" title=${tip("Sessions and hosts")} aria-label=${`Sessions and hosts ${host}`}
                    aria-haspopup=${noShell ? "dialog" : "listbox"} @mousedown=${noShell ? keepFocus : this.toggle} @click=${() => noShell && this.on.palette()}>${symbol("host")}${host}</button>
                <input type="text" role="combobox" aria-label="Folder" aria-expanded=${String(Boolean(this.folders))} aria-controls="offered"
                    aria-activedescendant=${this.at < 0 ? nothing : `offered-${this.at}`} title=${this.editing ? nothing : s.dir}
                    autocomplete="off" autocapitalize="off" spellcheck="false" ?disabled=${noShell}
                    @focus=${this.focused} @blur=${this.blurred} @input=${this.typed} @keydown=${this.key}
                    @mouseup=${() => this.clicked && this.input.selectionStart === this.input.selectionEnd && this.input.select()}
                    @mousedown=${() => (this.clicked = !this.editing)}>
                <span class="states" @mousedown=${keepFocus}>
                    ${problem ? html`<span class="problem">${problem}</span>` : nothing}
                    ${client.modes.map((m) => html`<span>${m}</span>`)}
                    ${s.status.map((st) => html`<span class=${st.icon === "vcs" ? "vcs" : ""} title=${st.name}>${st.icon === "vcs" ? symbol("vcs") : nothing}${st.text}</span>`)}
                </span>
                <button type="button" class="chevron" tabindex="-1" aria-label="Places to go" title=${tip("Places to go")} ?disabled=${noShell}
                    @mousedown=${this.toggle}>${symbol("chevron")}</button>
                ${this.shown.length ? html`<div class="offered" id="offered" role="listbox" aria-label="Places to go" @mousedown=${keepFocus}>
                    ${this.shown.map((c, i) => html`
                        ${c.group !== this.shown[i - 1]?.group ? html`<div class="group" role="presentation">${c.group}</div>` : nothing}
                        <div class="choice" role="option" id=${`offered-${i}`} aria-selected=${String(i === this.at)} aria-disabled=${String(!c.run)}
                            @click=${() => this.choose(c)}><span class="text">${c.text}</span>${c.detail ? html`<span class="detail">${c.detail}</span>` : nothing}</div>`)}
                </div>` : nothing}
            </div>
            <button type="button" class="tool more" title="Menu" aria-label="Menu" aria-haspopup="menu" .popoverTargetElement=${this.menu}
                @mousedown=${keepFocus}>${symbol("more")}</button>
            ${windowButtons(this.frame, "right")}`;
    }
}

/**
 * What folders have in common, if that's more than was typed.
 * @param {string[]} folders
 * @param {string} typed
 */
function common(folders, typed) {
    let same = folders[0];
    for (const f of folders) while (!f.startsWith(same)) same = same.slice(0, -1);
    return same.length > typed.length ? same : typed;
}

customElements.define("rag-nav", NavElement);
