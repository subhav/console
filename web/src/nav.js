/**
 * <rag-nav>: the bar about the tab in front, under the tabs, or in the
 * window's title bar with them under it (platform.js): back, forward
 * and home, through its folders; its address; and the window's menu.
 *
 * The address is the machine, if it's another, and the folder commands run
 * in, which is a box to type another in: going there runs no command. While
 * it's typed, it offers the folders it may go on to; empty, or from its
 * chevron, those the shell has been in. At its end is the shell's state
 * worth showing (the repo's branch, say).
 */
import {LitElement, html, nothing} from "lit";
import {keyFor} from "./keymap.js";
import {icons, platform, tip} from "./platform.js";
import {moveBy, windowButtons} from "./title-bar.js";
import {keepFocus} from "./toast.js";

/** How many of the folders the shell has been in are offered. */
const RECENT = 12;

const canvas = document.createElement("canvas").getContext("2d");

export class NavElement extends LitElement {
    /**
     * @param {import("./menu.js").MenuElement} menu the window's
     * @param {object} on
     * @param {() => void} on.places the other sessions and hosts
     * @param {(host: string, dir: string) => void} on.goToHost a folder on
     *     another machine: "devbox:~/src"
     * @param {() => void} on.newTab
     * @param {(text: string) => void} on.note
     * @param {import("./window.js").Frame} [frame] if this is the title bar
     */
    constructor(menu, on, frame) {
        super();
        this.menu = menu;
        this.on = on;
        this.frame = frame;
        if (frame) this.classList.add("frame");
        moveBy(this, frame);
        /** @type {import("./client.js").Client | null} the console in front */
        this.client = null;
        /** How many sessions on its host have no window. */
        this.detached = 0;
        /** Whether the address is being typed. */
        this.editing = false;
        /** @type {string[] | null} the folders offered, or null if the list's closed */
        this.offered = null;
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
        this.offered = null;
        this.at = -1;
        this.requestUpdate();
    }

    /** @param {string[]} folders */
    offer(folders) {
        this.offered = folders.length ? folders : null;
        this.at = -1;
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
        if (!text) return this.offer(this.recent());
        const folders = await this.session.folders(text);
        if (asked === this.asked) this.offer(folders.filter((f) => f !== text));
    }

    /** @param {MouseEvent} e */
    chevron(e) {
        e.preventDefault();
        if (this.offered) return this.close();
        this.edit();
        this.asked++;
        this.offer(this.recent());
    }

    /** @param {KeyboardEvent} e */
    key(e) {
        if (e.isComposing || e.ctrlKey || e.metaKey || e.altKey) return;
        const n = this.offered?.length ?? 0;
        if (e.key === "Enter") {
            this.go(this.offered?.[this.at] ?? this.input.value);
        } else if (e.key === "Escape") {
            if (this.offered) this.close();
            else this.leave();
        } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            if (!n) this.offer(this.recent());
            // Past either end, to what's typed.
            else this.at = (this.at + 1 + (e.key === "ArrowDown" ? 1 : n) + n + 1) % (n + 1) - 1;
            this.requestUpdate();
        } else if (e.key === "Tab" && !e.shiftKey && this.offered && this.input.value) {
            // As a shell completes: the one selected, or all they have in common.
            const chosen = this.offered[this.at] ?? (n === 1 ? this.offered[0] : "");
            this.input.value = chosen ? `${chosen}/` : common(this.offered, this.input.value);
            this.typed();
        } else return;
        e.preventDefault();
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

    /** @param {string} name @param {import("lit").TemplateResult} icon @param {boolean} on @param {() => void} run @param {string} [key] */
    tool(name, icon, on, run, key) {
        return html`<button type="button" class="tool" title=${tip(name, key)} aria-label=${name} ?disabled=${!on}
            @mousedown=${keepFocus} @click=${run}>${icon}</button>`;
    }

    render() {
        const {client} = this;
        if (!client) return nothing;
        const s = client.session;
        const idle = s.connected && !s.running && !s.ended;
        const problem = s.shellName && !s.connected && !s.ended ? "Disconnected" : "";
        const host = [s.host, this.detached ? `${this.detached} detached` : ""].filter(Boolean).join(" · ");
        return html`
            ${windowButtons(this.frame, "left")}
            ${this.tool("Back", icons.back, idle && s.back, () => s.move(true), keyFor("prompt", "previousDir"))}
            ${this.tool("Forward", icons.forward, idle && s.forward, () => s.move(false), keyFor("prompt", "nextDir"))}
            ${this.tool("Home", icons.home, idle && s.dir !== s.home, () => s.goTo("~"))}
            ${platform.tabsOnTop ? nothing : html`<button type="button" class="tool new" title=${tip("New tab", keyFor("window", "newTab"))} aria-label="New tab"
                @mousedown=${keepFocus} @click=${() => this.on.newTab()}>${icons.newTab}</button>`}
            <div class="address ${this.editing ? "editing" : ""}">
                <button type="button" class="host" title=${tip("Sessions and hosts", keyFor("everywhere", "places"))} aria-label=${`Sessions and hosts ${host}`}
                    aria-haspopup="dialog" @mousedown=${keepFocus} @click=${() => this.on.places()}>${icons.host}${host}</button>
                <input type="text" role="combobox" aria-label="Folder" aria-expanded=${String(Boolean(this.offered))} aria-controls="folders"
                    aria-activedescendant=${this.at < 0 ? nothing : `folder-${this.at}`} title=${this.editing ? nothing : s.dir}
                    autocomplete="off" autocapitalize="off" spellcheck="false" ?disabled=${!s.shellName || s.ended}
                    @focus=${this.focused} @blur=${this.blurred} @input=${this.typed} @keydown=${this.key}
                    @mouseup=${() => this.clicked && this.input.selectionStart === this.input.selectionEnd && this.input.select()}
                    @mousedown=${() => (this.clicked = !this.editing)}>
                <span class="states" @mousedown=${keepFocus}>
                    ${problem ? html`<span class="problem">${problem}</span>` : nothing}
                    ${client.modes.map((m) => html`<span>${m}</span>`)}
                    ${s.status.map((st) => html`<span class=${st.icon === "vcs" ? "vcs" : ""} title=${st.name}>${st.icon === "vcs" ? icons.vcs : nothing}${st.text}</span>`)}
                </span>
                <button type="button" class="chevron" tabindex="-1" aria-label="Recent folders" title=${tip("Recent folders")} ?disabled=${!s.shellName || s.ended}
                    @mousedown=${this.chevron}>${icons.chevron}</button>
                ${this.offered ? html`<div class="offered" id="folders" role="listbox" aria-label="Folders" @mousedown=${keepFocus}>
                    ${this.offered.map((f, i) => html`<div role="option" id=${`folder-${i}`} aria-selected=${String(i === this.at)}
                        @click=${() => this.go(f)}>${f}</div>`)}
                </div>` : nothing}
            </div>
            <button type="button" class="tool more" title="Menu" aria-label="Menu" aria-haspopup="menu" .popoverTargetElement=${this.menu}
                @mousedown=${keepFocus}>${icons.more}</button>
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
