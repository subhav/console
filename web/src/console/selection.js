/**
 * The selected command: clicking one or Ctrl-Up and Ctrl-Down select it,
 * and then it has the keyboard, for reading through its output, folding
 * it, finding in it and copying it. Typing anything else goes to the prompt.
 * Selection and focus go together: selecting focuses the command, and the
 * focus leaving it unselects it. So a selected command always has the focus.
 *
 * @typedef {import("./session.js").Command<import("./output.js").OutputView>} Command
 *
 * What its commands are in, the console, as far as it needs to know:
 * @typedef {import("lit").LitElement & {
 *     session: import("./session.js").Session<import("./output.js").OutputView>,
 *     scroller: import("./scroller.js").Scroller,
 *     finder: {show(): void},
 *     commandEl(c: Command): HTMLElement | null,
 *     focusInput(): void,
 *     typeInput(text: string): void,
 * }} Host
 */
import {bindings, dispatch} from "../ui/keys.js";
import {KEYMAP} from "./keymap.js";
import {paging} from "./session.js";

export class Selection {
    /** @param {Host} host */
    constructor(host) {
        this.host = host;
        /** @type {Command | null} */
        this.current = null;
    }

    /** The selected command; host gets a "selected" event as it changes. */
    get selected() {
        return this.current;
    }

    set selected(c) {
        if (c === this.current) return;
        this.current = c;
        this.host.dispatchEvent(new Event("selected"));
    }

    /**
     * Selects the command before or after the selected one (from the prompt,
     * the last command). Past the last command, back to the prompt.
     * @param {number} by -1 or 1
     */
    move(by) {
        const commands = this.host.session.commandList;
        const i = this.selected ? commands.indexOf(this.selected) : commands.length;
        const next = commands[Math.max(0, i + by)];
        if (next) this.select(next);
        else this.unselect(true);
    }

    /**
     * Selects a command: it takes the keyboard focus, and is scrolled into
     * view (see Scroller.toCommand), or to the top of it, or not at all.
     * @param {Command} c
     * @param {"reveal" | "top" | "none"} [scroll]
     */
    select(c, scroll = "reveal") {
        const host = this.host;
        // Focus first: a re-render removing the old command's tabindex while
        // it has the focus would blur it, and blurring unselects.
        const el = host.commandEl(c);
        if (!el) return;
        el.tabIndex = -1;
        el.focus({preventScroll: true});
        this.selected = c;
        // A paged command keeps its place at the top as its output comes in.
        if (host.scroller.kept !== c) host.scroller.release();
        host.requestUpdate();
        if (scroll !== "none") host.scroller.toCommand(el, scroll);
    }

    /**
     * A click in a command selects it, without moving the view. Not a click
     * on a control, nor one that ends a text selection: dragging still
     * selects text.
     * @param {MouseEvent} e
     */
    click(e) {
        const target = /** @type {Element} */ (e.target);
        const el = target.closest(".command");
        if (!(el instanceof HTMLElement) || target.closest("a, button, .markers") || !getSelection()?.isCollapsed) return;
        const c = this.host.session.find(Number(el.dataset.id));
        if (c && c !== this.selected) this.select(c, "none");
    }

    /**
     * Back to the prompt, and with follow, to the end of the output.
     * @param {boolean} follow
     */
    unselect(follow) {
        this.selected = null;
        this.host.requestUpdate();
        this.host.focusInput();
        if (follow) this.host.scroller.toEnd();
    }

    /**
     * Keys on the selected command: moving between commands, folding, and
     * reading within its output.
     * @param {KeyboardEvent} e
     */
    key(e) {
        const host = this.host;
        const c = this.selected;
        const el = c && host.commandEl(c);
        if (!c || !el || e.target !== el) return;
        const commands = host.session.commandList;
        /**
         * @param {boolean} collapsed
         * @param {boolean} all every command's output, not just c's
         */
        const fold = (collapsed, all) => {
            for (const target of all ? commands : [c]) target.output.setCollapsed(collapsed);
            host.requestUpdate();
            host.scroller.toCommand(el, all ? "top" : "reveal");
        };
        /** @param {"line+" | "line-" | "page+" | "page-" | "top" | "bottom"} how */
        const read = (how) => () => host.scroller.within(el, how);
        const handled = dispatch(e, bindings(KEYMAP.selection, {
            lineDown: read("line+"),
            lineUp: read("line-"),
            pageDown: read("page+"),
            pageUp: read("page-"),
            top: read("top"),
            bottom: read("bottom"),
            first: () => this.select(/** @type {Command} */ (commands[0])),
            last: () => this.select(/** @type {Command} */ (commands.at(-1))),
            fold: () => fold(true, false),
            unfold: () => fold(false, false),
            foldAll: () => fold(true, true),
            unfoldAll: () => fold(false, true),
            find: () => host.finder.show(),
            // Back to the prompt, and to the end, unless that would read on
            // through paged output.
            unselect: () => this.unselect(!host.session.commands.some(paging)),
        }));
        // Any other character is the start of something to type.
        if (!handled && e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
            e.preventDefault();
            this.unselect(false);
            host.typeInput(e.key);
        }
    }

    /**
     * Leaving the selected command (clicking elsewhere, Tab) unselects it.
     * @param {FocusEvent} e
     */
    blur(e) {
        const to = /** @type {Element | null} */ (e.relatedTarget);
        if (this.selected && !to?.closest(".command")) {
            this.selected = null;
            this.host.requestUpdate();
        }
    }
}
