/**
 * The output of one command, as DOM that it updates itself.
 *
 * The server renders output into cells of lines (see
 * cmd/console/session/output.go): final lines, sent once, and the few live
 * lines at the end of the last cell, with the program's cursor, sent as
 * they change. This draws them. Final lines are added to the DOM once, in
 * blocks; live lines are redrawn at most once per animation frame.
 *
 * A long output shows the last LIMIT lines of each cell, after a note saying
 * how many come before. Scrolled to, the note gives way to them, STEP at a
 * time, asked of the server. Blocks use content-visibility so the browser
 * skips layout and paint for those scrolled out of view.
 *
 * @typedef {import("./protocol").Stream} Stream
 * @typedef {import("./protocol").Update} Update
 * @typedef {import("./style.js").Line} Line
 */
import {styleToCSS, linkTarget, lineText} from "./style.js";
import {recognize, annotate} from "./recognize.js";
import {Screen} from "./screen.js";

const BLOCK_LINES = 200;
const LINE_HEIGHT = 13 * 1.45; // px, from app.css
const LIMIT = 10000;
const STEP = 2000;

/**
 * @param {Line} line
 * @param {Node} parent
 * @param {import("./recognize.js").Context} context
 * @param {number} [caret] the column to show the program's cursor at
 */
function appendLine(line, parent, context, caret) {
    const found = recognize(lineText(line), context);
    if (found.kind) {
        // The line in an element of its own, to style as what it is.
        const el = document.createElement("span");
        el.className = `${found.kind}${found.level ? ` level-${found.level}` : ""}`;
        parent.appendChild(el);
        parent = el;
    }
    let pieces = annotate(line, found.marks);
    if (caret !== undefined) pieces = withCaret(pieces, caret);
    for (const {span, parts} of pieces) {
        if (span === CARET) {
            const el = document.createElement("span");
            el.className = "caret";
            parent.appendChild(el);
            continue;
        }
        if (!parts.length) {
            appendSpan(span, parent);
            continue;
        }
        const el = document.createElement("span");
        el.className = parts.map((p) => `log-${p}`).join(" ");
        appendSpan(span, el);
        parent.appendChild(el);
    }
}

/**
 * The gutter of output a program wrote while reading keys with echo off: it
 * showed what was typed itself, so its output is a terminal's, typing and
 * all, not output alone.
 */
const TERMINAL_ICON = `<svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true"><path d="M3 4.5l3.5 3.5-3.5 3.5M8.5 12h5" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/></svg>`;

/** Stands for the cursor among a line's pieces. */
const CARET = {text: ""};

/**
 * A line's pieces with the cursor among them at a column, after spaces to
 * it if the line is shorter.
 * @param {{span: import("./style.js").Span, parts: import("./recognize.js").Part[]}[]} pieces
 * @param {number} col in characters (code points), as the server counts
 */
function withCaret(pieces, col) {
    /** @type {typeof pieces} */
    const out = [];
    let pos = 0;
    let placed = false;
    for (const p of pieces) {
        const chars = [...p.span.text];
        const end = pos + chars.length;
        if (!placed && col < end) {
            const cut = col - pos;
            if (cut > 0) out.push({span: {...p.span, text: chars.slice(0, cut).join("")}, parts: p.parts});
            out.push({span: CARET, parts: []});
            out.push({span: {...p.span, text: chars.slice(cut).join("")}, parts: p.parts});
            placed = true;
        } else {
            out.push(p);
        }
        pos = end;
    }
    if (!placed) {
        if (col > pos) out.push({span: {text: " ".repeat(col - pos)}, parts: []});
        out.push({span: CARET, parts: []});
    }
    return out;
}

/**
 * @param {import("./style.js").Span} span
 * @param {Node} parent
 */
function appendSpan(span, parent) {
    const css = styleToCSS(span.style);
    const link = span.style?.link;
    if (link) {
        // A web link opens in a new tab; a file link, through the server
        // (see Console.clickLink). Any other still shows where it goes.
        const target = linkTarget(link);
        const el = document.createElement(target ? "a" : "span");
        el.className = target ? `link ${target.kind}` : "link dead";
        if (target) {
            const a = /** @type {HTMLAnchorElement} */ (el);
            a.href = target.href;
            if (target.kind === "web") {
                a.target = "_blank";
                a.rel = "noopener noreferrer";
            }
        }
        el.title = link;
        el.style.cssText = css;
        el.textContent = span.text;
        parent.appendChild(el);
    } else if (css) {
        const el = document.createElement("span");
        el.style.cssText = css;
        el.textContent = span.text;
        parent.appendChild(el);
    } else {
        parent.appendChild(document.createTextNode(span.text));
    }
}

/** A cell of output, as the server makes them: a run from one stream, a page, or a terminal's. */
class Cell {
    /**
     * @param {number} n its number in the command's output, or -1 if it's
     *     the client's own
     * @param {Stream} stream
     * @param {boolean} isShell output of the shell itself, not a command
     * @param {() => void} onFold called when the user folds or unfolds it
     * @param {import("./recognize.js").Context} context
     */
    constructor(n, stream, isShell, onFold, context) {
        this.n = n;
        this.stream = stream;
        this.context = context;

        this.el = document.createElement("div");
        this.el.className = `cell ${stream}${isShell ? " shell" : ""}`;
        const gutter = document.createElement("span");
        gutter.className = "gutter";
        gutter.textContent = stream === "stderr" ? "⨯" : stream === "stdin" ? "›" : isShell ? "" : "‹";
        const body = document.createElement("div");
        body.className = "body";
        /** @type {HTMLElement | null} says how many lines come before those shown, if any */
        this.note = null;
        this.final = document.createElement("div");
        this.live = document.createElement("div");
        body.append(this.final, this.live);
        this.el.append(gutter, body);
        this.gutter = gutter;
        if (!isShell) {
            // Clicking the gutter folds the output into a chip; the chip
            // unfolds it. (Once there's more than a line: see draw.)
            gutter.addEventListener("click", () => {
                if (!this.foldable) return;
                this.setCollapsed(true);
                onFold();
            });
            this.expand = document.createElement("button");
            this.expand.className = "expand chip";
            // Three periods: heavier than an ellipsis, for a button.
            this.expand.textContent = "...";
            this.expand.addEventListener("click", () => {
                this.setCollapsed(false);
                onFold();
            });
            this.el.append(this.expand);
        }

        /** How many final lines to show. */
        this.limit = LIMIT;
        /** Final lines shown, and before them, not. */
        this.lines = 0;
        this.omitted = 0;
        /** @type {Line[]} final lines to show */
        this.pending = [];
        /** @type {Line[]} */
        this.liveLines = [];
        /** @type {[number, number] | null} the cursor among the live lines: row, column */
        this.cursor = null;
        /** Show the cursor's line as the input's prompt instead of here. */
        this.inline = false;
        /** @type {Line | null} the line shown as the prompt, if inline */
        this.prompt = null;
        /** Show the program's cursor: it reads keys, and this is its last cell. */
        this.showCursor = false;
        /** @type {HTMLElement | null} the prompt a stdin cell's input follows */
        this.lead = null;
        /** @type {HTMLElement | null} block being filled */
        this.block = null;
        this.blockLines = 0;
    }

    /** Shows it as a terminal's: typing and output together. */
    markInteractive() {
        this.el.classList.add("interactive");
        this.gutter.innerHTML = TERMINAL_ICON;
    }

    /** Whether it can be folded: output of a command, of more than a line. */
    get foldable() {
        return this.el.classList.contains("foldable");
    }

    /** @param {boolean} collapsed */
    setCollapsed(collapsed) {
        if (collapsed && !this.foldable) return;
        this.el.classList.toggle("collapsed", collapsed);
        if (!this.expand) return;
        if (collapsed) {
            const lines = this.omitted + this.lines + this.pending.length + this.liveLines.length;
            this.expand.title = `Show ${lines.toLocaleString()} line${lines === 1 ? "" : "s"}`;
        }
    }

    /**
     * More final lines, from line from on. Lines the server skipped, as they
     * came too fast, are as if dropped: shown when scrolled to.
     * @param {number} from
     * @param {Line[]} lines
     */
    addLines(from, lines) {
        const next = this.omitted + this.lines + this.pending.length;
        if (from > next) {
            this.final.replaceChildren();
            this.block = null;
            this.pending = [];
            this.omitted = from;
            this.lines = 0;
        }
        this.pending.push(...lines.slice(Math.max(0, next - from)));
    }

    /** Whether the cursor is at the end of the last line, after some text: where a prompt ("Name: ") leaves it. */
    atPrompt() {
        const last = this.liveLines.at(-1);
        const c = this.cursor;
        return Boolean(last && c && c[0] === this.liveLines.length - 1 && c[1] > 0 && c[1] === [...lineText(last)].length);
    }

    draw() {
        // Lines that would be dropped as soon as shown aren't.
        if (this.pending.length > this.limit) {
            const over = this.pending.length - this.limit;
            this.final.replaceChildren();
            this.block = null;
            this.omitted += this.lines + over;
            this.lines = 0;
            this.pending.splice(0, over);
        }
        for (const line of this.pending) this.addLine(line);
        this.pending = [];
        // Keep to the limit by whole blocks.
        for (let first = /** @type {HTMLElement | null} */ (this.final.firstElementChild);
            first && first !== this.block && this.lines - Number(first.dataset.lines) >= this.limit;
            first = /** @type {HTMLElement | null} */ (this.final.firstElementChild)) {
            first.remove();
            this.lines -= Number(first.dataset.lines);
            this.omitted += Number(first.dataset.lines);
        }
        if (this.omitted) this.showNote();

        const live = [...this.liveLines];
        this.prompt = this.inline && this.atPrompt() ? live.pop() ?? null : null;
        this.live.replaceChildren();
        // Goes before the first line, final or not; addLine moves it there.
        if (this.lead && !this.lead.parentElement?.classList.contains("block")) this.live.appendChild(this.lead);
        // The cursor, on a line of its own after a newline, has one to be on.
        const at = this.showCursor && !this.prompt ? this.cursor : null;
        if (at && at[0] === live.length) live.push([]);
        live.forEach((line, k) => {
            if (k) this.live.appendChild(document.createTextNode("\n"));
            appendLine(line, this.live, this.context, at?.[0] === k ? at[1] : undefined);
        });
        // A cell whose only line is the prompt has nothing to show here.
        const shown = this.omitted + this.lines + live.length + (this.lead ? 1 : 0);
        this.el.hidden = shown === 0;
        // A line folded would take as much room as it does.
        if (this.expand && !this.foldable && shown > 1) {
            this.el.classList.add("foldable");
            this.gutter.title = "Collapse output";
        }
    }

    /** @param {Line} line */
    addLine(line) {
        if (!this.block || this.blockLines >= BLOCK_LINES) {
            if (this.block) this.complete(this.block, this.blockLines);
            this.block = document.createElement("div");
            this.block.className = "block";
            this.final.appendChild(this.block);
            this.blockLines = 0;
        }
        if (this.lead && this.lines + this.omitted === 0) this.block.appendChild(this.lead);
        appendLine(line, this.block, this.context);
        // Each final line ends in a newline, so empty lines keep their height.
        this.block.appendChild(document.createTextNode("\n"));
        this.blockLines++;
        this.lines++;
    }

    /**
     * Lets the browser skip rendering a block that's off screen, once no
     * more lines go in it. (A block still filling keeps rendering: skipped,
     * it would keep the size it had when last on screen, and the output would
     * seem shorter than it is.) The size it's given until first rendered is
     * an estimate, which avoids forcing layout; after that, "auto" makes the
     * browser remember its real size.
     * @param {HTMLElement} block
     * @param {number} lines
     */
    complete(block, lines) {
        block.dataset.lines = String(lines);
        // Height only: contain-intrinsic-size with one length sets the width
        // too, and a block that wide would widen the whole column.
        block.style.containIntrinsicHeight = `auto ${lines * LINE_HEIGHT}px`;
        block.classList.add("complete");
    }

    /**
     * The text it shows, collapsed or not, with a line saying if lines come
     * before.
     */
    text() {
        const note = this.note ? `${this.note.textContent}\n` : "";
        const live = this.live.textContent ?? "";
        return `${note}${this.final.textContent}${live}${live ? "\n" : ""}`;
    }

    /** Says how many lines come before those shown. */
    showNote() {
        if (!this.note) {
            this.note = document.createElement("div");
            this.note.className = "omitted";
            this.final.before(this.note);
        }
        this.note.textContent = `… ${this.omitted.toLocaleString()} earlier lines`;
    }

    /**
     * Shows lines that come before those it shows, the last of them.
     * @param {Line[]} lines
     */
    prepend(lines) {
        const first = this.final.firstChild;
        for (let i = 0; i < lines.length; i += BLOCK_LINES) {
            const block = document.createElement("div");
            block.className = "block";
            const some = lines.slice(i, i + BLOCK_LINES);
            for (const line of some) {
                appendLine(line, block, this.context);
                block.appendChild(document.createTextNode("\n"));
            }
            this.complete(block, some.length);
            this.final.insertBefore(block, first);
        }
        if (this.lead?.parentElement?.classList.contains("block")) this.final.firstElementChild?.prepend(this.lead);
        // Kept, as asked for, as more comes.
        this.lines += lines.length;
        this.limit += lines.length;
        this.omitted -= lines.length;
        if (this.omitted > 0) {
            this.showNote();
        } else {
            this.note?.remove();
            this.note = null;
        }
    }
}

export class OutputView {
    /**
     * @param {object} opts
     * @param {boolean} [opts.isShell] output of the shell, between commands
     * @param {() => void} [opts.onRender] called after the DOM changes
     * @param {() => void} [opts.onFold] called when the user folds or unfolds a cell
     * @param {string} [opts.dir] the directory it ran in, for relative paths in it
     * @param {(cell: number, from: number, to: number) => Promise<Line[] | string>} [opts.range]
     *     a cell's final lines, from the server; or why not
     */
    constructor({isShell = false, onRender = () => {}, onFold = () => {}, dir = "", range = async () => "No lines are kept."} = {}) {
        this.isShell = isShell;
        this.context = {dir};
        this.onRender = onRender;
        this.onFold = onFold;
        this.range = range;
        this.el = document.createElement("div");
        this.el.className = "output";
        /** @type {Cell[]} */
        this.cells = [];
        /** @type {Set<Cell>} */
        this.dirty = new Set();
        this.frame = 0;
        /** @type {Screen | null} the program's screen, while it uses the full screen */
        this.screen = null;
        /**
         * The partial line the program left the cursor after, such as
         * "Name: ", while setInlinePrompt is on. Shown in front of the input,
         * as a terminal would echo typing after it; updated in place.
         */
        this.promptEl = document.createElement("span");
        this.promptEl.className = "prompt-text";
        this.inline = false;
        this.cursor = false;
        /** Loading earlier lines, one cell at a time: see showEarlier. */
        this.loading = Promise.resolve("");
        this.notes = new IntersectionObserver((entries) => {
            for (const e of entries) {
                const cell = this.cells.find((c) => c.note === e.target);
                if (e.isIntersecting && cell) this.showEarlier(cell, STEP);
            }
        });
    }

    /** The line in front of the input, while there is one. */
    promptText() {
        return this.promptEl.textContent ?? "";
    }

    /** All of its text, as shown, in order. */
    text() {
        this.flush();
        return this.cells.filter((c) => !c.el.hidden).map((c) => c.text()).join("");
    }

    /** How many lines come before those shown. */
    get omitted() {
        return this.cells.reduce((n, c) => n + c.omitted, 0);
    }

    /**
     * Shows all the lines.
     * @returns {Promise<string>} once shown, ""; else why not
     */
    async showAll() {
        for (const c of this.cells) {
            const why = await this.showEarlier(c, Infinity);
            if (why) return why;
        }
        return "";
    }

    /**
     * Shows up to n more of the lines before those a cell shows, asked of
     * the server, keeping the view where it is.
     * @param {Cell} cell
     * @param {number} n
     * @returns {Promise<string>} once shown, ""; else why not
     */
    showEarlier(cell, n) {
        this.loading = this.loading.then(async () => {
            if (!cell.omitted) return "";
            const got = await this.range(cell.n, Math.max(0, cell.omitted - n), cell.omitted);
            if (typeof got === "string") {
                if (cell.note) {
                    cell.note.textContent += `: ${got}`;
                    this.notes.unobserve(cell.note);
                }
                return got;
            }
            const anchor = cell.final.firstElementChild;
            const top = anchor?.getBoundingClientRect().top ?? 0;
            const note = cell.note;
            cell.prepend(got);
            // Where the browser doesn't keep the view where it was, as
            // scrolled to the top, keep it.
            const cells = this.el.closest(".cells");
            if (anchor && cells) cells.scrollTop += anchor.getBoundingClientRect().top - top;
            // A note still in view gives way to more.
            if (note) this.notes.unobserve(note);
            if (cell.note) this.notes.observe(cell.note);
            this.onRender();
            return "";
        });
        return this.loading;
    }

    /** Cells that show something, which can be folded. */
    get foldable() {
        return this.cells.filter((c) => !c.el.hidden && c.foldable);
    }

    /** Whether there's output, all of it collapsed. */
    get collapsed() {
        const shown = this.foldable;
        return shown.length > 0 && shown.every((c) => c.el.classList.contains("collapsed"));
    }

    /** @param {boolean} collapsed */
    setCollapsed(collapsed) {
        for (const c of this.foldable) c.setCollapsed(collapsed);
    }

    /** Collapses all of it, or expands it all if it's all collapsed. */
    toggleCollapsed() {
        this.setCollapsed(!this.collapsed);
    }

    /**
     * Whether the last line, if the cursor is at its end, belongs in front of
     * the input (promptEl) instead of in the output. Turn it on while the
     * command waits for line input: in raw mode the program echoes itself.
     * @param {boolean} on
     */
    setInlinePrompt(on) {
        if (on === this.inline) return;
        this.inline = on;
        const last = this.cells.at(-1);
        if (last) {
            last.inline = on;
            this.dirty.add(last);
            this.flush();
        }
    }

    /**
     * An update of its output from the server: a cell, its lines, its live
     * lines, or output for the full screen.
     * @param {Extract<Update, {type: "cell" | "lines" | "live" | "output"}>} u
     */
    apply(u) {
        if (u.type === "output") {
            if (u.stream !== "stdin") this.screen?.write(u.data);
            return;
        }
        if (u.type === "cell") {
            const known = this.cells.find((c) => c.n === u.cell);
            if (known) {
                if (u.interactive) known.markInteractive();
                return;
            }
            const cell = this.add(u.cell, u.stream);
            if (u.interactive) cell.markInteractive();
            cell.el.classList.toggle("page", Boolean(u.page));
            if (u.lead) {
                cell.lead = document.createElement("span");
                cell.lead.className = `lead ${this.cells.at(-2)?.stream ?? "stdout"}`;
                appendLine(u.lead, cell.lead, this.context);
            }
            return;
        }
        const cell = this.cells.find((c) => c.n === u.cell);
        if (!cell) return;
        if (u.type === "lines") {
            cell.addLines(u.from, u.content ?? []);
        } else {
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
            // Only the last cell can hold the prompt, or the cursor.
            last.inline = last.showCursor = false;
            this.dirty.add(last);
        }
        const cell = new Cell(n, stream, this.isShell, () => this.onFold(), this.context);
        cell.inline = this.inline;
        cell.showCursor = this.cursor && (stream === "stdout" || stream === "stdin");
        this.cells.push(cell);
        this.el.appendChild(cell.el);
        this.dirty.add(cell);
        return cell;
    }

    /**
     * A note of the client's own, such as that the connection was lost.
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

    /**
     * The program switched to the full screen, or back. Its screen hides
     * the output before it while it's shown, as in a terminal.
     * @param {boolean} on
     */
    setFullScreen(on) {
        if (on === Boolean(this.screen)) return;
        if (on) {
            this.screen = new Screen();
            this.el.appendChild(this.screen.el);
        } else {
            this.screen?.dispose();
            this.screen = null;
        }
        this.el.classList.toggle("full-screen", on);
        this.onRender();
    }

    flush() {
        cancelAnimationFrame(this.frame);
        this.frame = 0;
        for (const cell of this.dirty) {
            const note = cell.note;
            cell.draw();
            if (cell.note && !note) this.notes.observe(cell.note);
        }
        this.dirty.clear();
        const prompt = this.cells.at(-1)?.prompt;
        this.promptEl.replaceChildren();
        if (prompt) appendLine(prompt, this.promptEl, this.context);
        this.onRender();
    }
}
