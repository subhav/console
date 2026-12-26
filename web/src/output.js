/**
 * The output of one command, as DOM that it updates itself.
 *
 * The server renders output into cells of lines (see
 * cmd/console/session/command.go): final lines, sent once, and the few live
 * lines at the end of the last cell, with the program's cursor, sent as
 * they change. This draws them: final lines in blocks, only those near the
 * view (asking the server for those it didn't send, or that went), and live
 * lines at most once per animation frame.
 *
 * @typedef {import("./protocol").Stream} Stream
 * @typedef {import("./protocol").Update} Update
 * @typedef {import("./style.js").Line} Line
 */
import {nothing, render} from "lit";
import {inputIcon, outputIcon, stderrIcon, terminalIcon} from "./icons.js";
import {continues} from "./style.js";
import {appendLine} from "./line.js";

const BLOCK_LINES = 200;
/** How many blocks are together in a group, so that as more come, the browser lays out only the last one again. */
const GROUP_BLOCKS = 100;

/**
 * A cell of output, as the server makes them: a run from one stream, a
 * page, or a terminal's.
 *
 * Its final lines are in blocks of BLOCK_LINES. Only blocks near the view
 * hold lines; the others stand in for theirs at a height, until scrolled
 * near (see OutputView.load). A block holds all the lines it can, so far:
 * lines are added to one only in order.
 */
class Cell {
    /**
     * @param {number} n its number in the command's output, or -1 if it's
     *     the client's own
     * @param {Stream} stream
     * @param {boolean} isShell output of the shell itself, not a command
     * @param {import("./recognize.js").Context} context
     */
    constructor(n, stream, isShell, context) {
        this.n = n;
        this.stream = stream;
        this.context = context;

        this.el = document.createElement("div");
        this.el.className = `cell ${stream}${isShell ? " shell" : ""}`;
        const gutter = document.createElement("span");
        gutter.className = "gutter";
        render(stream === "stderr" ? stderrIcon : stream === "stdin" ? inputIcon : isShell ? nothing : outputIcon, gutter);
        const body = document.createElement("div");
        body.className = "body";
        this.final = document.createElement("div");
        this.live = document.createElement("div");
        body.append(this.final, this.live);
        this.el.append(gutter, body);
        this.gutter = gutter;

        /** How many final lines it has. */
        this.total = 0;
        /** @type {HTMLElement[]} from first on */
        this.blocks = [];
        /** The last group of blocks, which new ones go in (see GROUP_BLOCKS). */
        this.group = document.createElement("div");
        /** @type {Set<number>} the blocks holding their lines */
        this.loaded = new Set();
        /** @type {Line[]} */
        this.liveLines = [];
        /** @type {[number, number] | null} the cursor among the live lines: row, column */
        this.cursor = null;
        /** Show the program's cursor: it reads keys, and this is its last cell. */
        this.showCursor = false;
    }

    /**
     * Shows it as a terminal's: a program that reads keys with echo off
     * shows what's typed itself, so its output is typing and all.
     */
    markInteractive() {
        this.el.classList.add("interactive");
        render(terminalIcon, this.gutter);
    }

    /**
     * More final lines, from line from on. Lines the server skipped, as they
     * came too fast, load when scrolled to.
     * @param {number} from
     * @param {Line[]} lines
     */
    addLines(from, lines) {
        const end = from + lines.length;
        if (end <= this.total) return;
        while (this.blocks.length * BLOCK_LINES < end) {
            if (this.blocks.length % GROUP_BLOCKS === 0 || !this.group.parentNode) {
                this.group = document.createElement("div");
                this.group.className = "group";
                this.final.append(this.group);
            }
            const block = document.createElement("div");
            block.className = "block";
            if (this.blocks.length * BLOCK_LINES >= from) this.loaded.add(this.blocks.length);
            this.blocks.push(block);
            this.group.append(block);
        }
        for (let i = Math.max(from, this.total); i < end; i++) {
            const b = Math.floor(i / BLOCK_LINES);
            if (this.loaded.has(b)) this.blocks[b].appendChild(this.lineEl(lines[i - from], i));
        }
        this.total = end;
    }

    /**
     * A line as an element.
     * @param {Line} line
     * @param {number} i its number, or -1 for a live line
     * @param {number} [caret]
     */
    lineEl(line, i, caret) {
        const el = document.createElement("div");
        el.className = continues(line) ? "line continues" : "line";
        appendLine(line, el, this.context, caret);
        return el;
    }

    draw() {
        const live = [...this.liveLines];
        // The cursor, on a line of its own after a newline, has one to be on.
        const at = this.showCursor ? this.cursor : null;
        if (at && at[0] === live.length) live.push([]);
        this.live.replaceChildren(...live.map((line, k) => this.lineEl(line, -1, at?.[0] === k ? at[1] : undefined)));
        // A cell whose only line is the prompt has nothing to show here.
        const shown = this.total + live.length;
        this.el.hidden = shown === 0;
    }
}

export class OutputView {
    /**
     * @param {object} opts
     * @param {boolean} opts.isShell output of the shell, between commands
     * @param {string} opts.dir the directory it ran in, for relative paths in it
     * @param {() => void} opts.onRender called after the output changes
     */
    constructor({isShell, dir, onRender}) {
        this.isShell = isShell;
        this.context = {dir};
        this.onRender = onRender;
        this.el = document.createElement("div");
        this.el.className = "output";
        /** @type {Cell[]} */
        this.cells = [];
        /** @type {Cell | null} rows the program keeps at the bottom, after the cells and not one of them */
        this.footer = null;
        /** @type {Set<Cell>} */
        this.dirty = new Set();
        this.frame = 0;
        this.cursor = false;
    }

    /** @param {number} n its number */
    cell(n) {
        return this.cells.find((c) => c.n === n);
    }

    /**
     * An update of its output from the server: a cell, its lines, its live
     * lines, its footer, or output for the full screen.
     * @param {Extract<Update, {type: "cell" | "lines" | "dropped" | "live" | "footer" | "output"}>} u
     */
    apply(u) {
        if (u.type === "output") return; // for a full screen
        if (u.type === "cell") {
            const known = this.cell(u.cell);
            if (known) {
                if (u.interactive) known.markInteractive();
                return;
            }
            const cell = this.add(u.cell, u.stream);
            if (u.interactive) cell.markInteractive();
            cell.el.classList.toggle("page", Boolean(u.page));
            return;
        }
        const cell = u.type === "footer" ? this.footer ??= this.addFooter() : this.cell(u.cell);
        if (!cell) return;
        if (u.type === "footer") {
            cell.liveLines = u.content ?? [];
        } else if (u.type === "lines") {
            cell.addLines(u.from, u.content ?? []);
        } else if (u.type === "live") {
            cell.liveLines = u.content ?? [];
            cell.cursor = u.cursor;
        }
        this.dirty.add(cell);
        this.frame ||= requestAnimationFrame(() => this.flush());
    }

    /**
     * A new cell, last.
     * @param {number} n
     * @param {Stream} stream
     */
    add(n, stream) {
        const last = this.cells.at(-1);
        if (last) {
            // Only the last cell can hold the cursor.
            last.showCursor = false;
            this.dirty.add(last);
        }
        const cell = new Cell(n, stream, this.isShell, this.context);
        cell.showCursor = this.cursor && (stream === "stdout" || stream === "stdin");
        this.cells.push(cell);
        this.el.insertBefore(cell.el, this.footer?.el ?? null);
        this.dirty.add(cell);
        return cell;
    }

    addFooter() {
        const cell = new Cell(-1, "stdout", this.isShell, this.context);
        cell.el.classList.add("footer");
        this.el.appendChild(cell.el);
        return cell;
    }

    /**
     * A note of the client's own, such as what the server says went wrong.
     * @param {string} text
     */
    note(text) {
        this.add(-1, "stderr").addLines(0, [[{text}]]);
        this.flush();
    }

    /**
     * Whether to show the program's cursor in its output: while it reads
     * keys.
     * @param {boolean} on
     */
    setCursor(on) {
        if (on === this.cursor) return;
        this.cursor = on;
        const last = this.cells.at(-1);
        if (last && (last.stream === "stdout" || last.stream === "stdin")) {
            last.showCursor = on;
            this.dirty.add(last);
            this.flush();
        }
    }

    /** Draws what changed, now. */
    flush() {
        cancelAnimationFrame(this.frame);
        this.frame = 0;
        for (const cell of this.dirty) cell.draw();
        this.dirty.clear();
        this.onRender();
    }
}
