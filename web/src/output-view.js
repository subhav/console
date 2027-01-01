/**
 * <rag-output>: a command's output, to look at beside the console it ran in,
 * as more is run there. More of it shows here too, as it comes, followed for
 * as long as the end is in view. A program that fills the screen shows only
 * in the console.
 */
import {highlighted} from "./editor.js";
import {inputIcon} from "./shell-icons.js";
import {render} from "lit";

/** @typedef {import("./output.js").OutputView} OutputView */

/** How near the end counts as there, in px. */
const END = 4;

export class OutputElement extends HTMLElement {
    icon = /** @type {const} */ ("output");

    /**
     * @param {import("./session.js").Session<OutputView>} session
     * @param {import("./session.js").Command<OutputView>} c
     */
    constructor(session, c) {
        super();
        this.session = session;
        this.command = c.id;
        this.heading = c.input.split("\n")[0];
        this.description = `${c.input}\n${c.dir}`;
        this.cells = document.createElement("div");
        this.cells.className = "cells";
        this.cells.tabIndex = 0;
        this.cells.role = "log";
        this.cells.ariaLabel = `Output of ${this.heading}`;
        const input = document.createElement("div");
        input.className = "cell input";
        const gutter = document.createElement("span");
        gutter.className = "gutter";
        render(inputIcon, gutter);
        const body = document.createElement("div");
        body.className = "body";
        body.append(highlighted(c.input));
        input.append(gutter, body);
        this.list = document.createElement("div");
        this.list.className = "commands";
        this.shown = document.createElement("div");
        this.shown.className = "command";
        this.shown.append(input);
        this.list.append(this.shown);
        this.cells.append(this.list);
        /** Whether the end is kept in view: a command that's running, till it's scrolled away from. */
        this.following = !c.done;
        this.cells.addEventListener("scroll", () => (this.following = this.atEnd));
        /** @type {OutputView | undefined} whose output this is a copy of */
        this.source = undefined;
        /** @type {OutputView | undefined} */
        this.output = undefined;
        // Connected again, the session has its commands anew.
        session.on("change", () => this.isConnected && this.copy());
        this.sized = new ResizeObserver(() => this.follow());
    }

    connectedCallback() {
        if (!this.cells.isConnected) this.append(this.cells);
        this.sized.observe(this.cells);
        this.sized.observe(this.list);
        this.copy();
    }

    disconnectedCallback() {
        this.sized.disconnect();
        if (this.output) this.source?.copies.delete(this.output);
        this.output?.dispose();
        this.source = this.output = undefined;
    }

    copy() {
        const source = this.session.find(this.command)?.output;
        if (!source || source === this.source) return; // or no longer kept: what's here stays
        if (this.output) {
            this.output.dispose();
            this.output.el.remove();
        }
        this.source = source;
        this.output = source.copy({steady: (change) => this.steady(change), onRender: () => this.follow()});
        this.shown.append(this.output.el);
    }

    get atEnd() {
        const {scrollTop, scrollHeight, clientHeight} = this.cells;
        return scrollTop + clientHeight >= scrollHeight - END;
    }

    follow() {
        if (this.following) this.cells.scrollTop = this.cells.scrollHeight;
    }

    /** Makes a change above, or in, what's in view, which stays. @param {() => void} change */
    steady(change) {
        const {top} = this.cells.getBoundingClientRect();
        const line = document.elementFromPoint(this.cells.getBoundingClientRect().left + 40, top + this.cells.clientHeight / 2)?.closest(".line");
        const was = line?.getBoundingClientRect().top;
        change();
        if (line?.isConnected && was !== undefined) this.cells.scrollTop += line.getBoundingClientRect().top - was;
        this.follow();
    }

    focus() {
        this.cells.focus({preventScroll: true});
    }
}

customElements.define("rag-output", OutputElement);
