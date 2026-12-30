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
import {continues, lineText} from "./style.js";
import {appendLine} from "./line.js";
import {Screen} from "./screen.js";
import {lineHeight} from "./appearance.js";

const BLOCK_LINES = 200;
/** How many blocks are together in a group, so that as more come, the browser lays out only the last one again. */
const GROUP_BLOCKS = 100;
/**
 * How tall a cell's blocks that aren't loaded can make it, in px: past that,
 * the last lines, in half of it, are as tall as they are, and all before them
 * are squeezed into the rest. So the scrollbar is as fine as it can be where the
 * user mostly is. (Chromium can't lay out a page taller than 2^25 px, and on
 * some systems crashes trying.)
 */
const MAX_CELL_HEIGHT = 1_000_000;
/** How near the view blocks are loaded, in px. */
const NEAR = 1500;

/** The lists of commands of all the page's consoles: commands' elements, and the shell's own outputs. */
const lists = /** @type {HTMLCollectionOf<HTMLElement>} */ (document.getElementsByClassName("commands"));
/** @type {WeakMap<Element, OutputView>} by their elements */
const views = new WeakMap();
/** @type {Set<OutputView>} those near the view when last checked */
let viewsNear = new Set();
let checking = 0;
/**
 * Checks the outputs near the view, or that were, whose blocks load as they
 * come near it. (An IntersectionObserver would cost every frame, for every
 * block.)
 */
function checkAll() {
    checking ||= requestAnimationFrame(() => {
        checking = 0;
        const before = viewsNear;
        viewsNear = new Set();
        for (const {children} of lists) {
            for (const i of nearView(children)) {
                const view = views.get(children[i]) ?? views.get(children[i].getElementsByClassName("output")[0]);
                if (view) viewsNear.add(view);
            }
        }
        for (const v of new Set([...before, ...viewsNear])) v.check();
    });
}
/**
 * Which of elements, one below another, are near the view.
 * @param {ArrayLike<Element>} els
 * @param {number} [from] the first to look at
 */
function nearView(els, from = 0) {
    const top = -NEAR, bottom = innerHeight + NEAR;
    // The first that ends below the top, then those that start above the bottom.
    let lo = from, hi = els.length - 1;
    while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if (els[mid].getBoundingClientRect().bottom < top) lo = mid + 1;
        else hi = mid;
    }
    const near = [];
    for (let i = lo; i < els.length; i++) {
        const box = els[i].getBoundingClientRect();
        if (box.top > bottom) break;
        if (box.bottom >= top) near.push(i);
    }
    return near;
}
addEventListener("scroll", checkAll, {capture: true, passive: true});
addEventListener("resize", checkAll);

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
        render(stream === "stderr" ? stderrIcon : stream === "stdin" ? inputIcon : isShell ? nothing : outputIcon, gutter);
        const body = document.createElement("div");
        body.className = "body";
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

        /** How many final lines it has. */
        this.total = 0;
        /** How many of them, the first, the server no longer keeps; shown as a line saying so. */
        this.dropped = 0;
        /** The first block that has any lines the server still keeps. */
        this.first = 0;
        /** Why the lines not loaded can't be, once they can't. */
        this.lost = "";
        /** A line at the top that says why the first lines aren't shown. */
        this.noteEl = document.createElement("div");
        this.noteEl.className = "line gone";
        this.noteEl.hidden = true;
        this.final.append(this.noteEl);
        /** The first block that isn't squeezed: see MAX_CELL_HEIGHT. */
        this.tail = 0;
        /** How much shorter those before it are than their lines, unless they're loaded. */
        this.scale = 1;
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
        /** Show the cursor's line as the input's prompt instead of here. */
        this.inline = false;
        /** @type {Line | null} the line shown as the prompt, if inline */
        this.prompt = null;
        /** Show the program's cursor: it reads keys, and this is its last cell. */
        this.showCursor = false;
        /** @type {HTMLElement | null} the prompt a stdin cell's input follows */
        this.lead = null;
    }

    /** Has it be as another is now. @param {Cell} cell */
    copy(cell) {
        if (cell.el.classList.contains("interactive")) this.markInteractive();
        this.el.classList.toggle("page", cell.el.classList.contains("page"));
        this.lead = /** @type {HTMLElement | null} */ (cell.lead?.cloneNode(true) ?? null);
        if (cell.n < 0) this.final.append(...[...cell.final.children].map((el) => el.cloneNode(true))); // not the server's: they're all here
        if (cell.n < 0) this.total = cell.total;
        else this.addLines(cell.total, []);
        this.drop(cell.dropped);
        if (cell.lost) this.lose(cell.lost);
        this.liveLines = cell.liveLines;
        this.cursor = cell.cursor;
    }

    /**
     * Shows it as a terminal's: a program that reads keys with echo off
     * shows what's typed itself, so its output is typing and all.
     */
    markInteractive() {
        this.el.classList.add("interactive");
        render(terminalIcon, this.gutter);
    }

    /** Whether it can be folded: output of a command, of more than a line. */
    get foldable() {
        return this.el.classList.contains("foldable");
    }

    /** @param {boolean} collapsed */
    setCollapsed(collapsed) {
        if (!this.expand || !this.foldable) return;
        this.el.classList.toggle("collapsed", collapsed);
        if (collapsed) {
            const lines = this.total + this.liveLines.length;
            this.expand.title = `Show ${lines.toLocaleString()} line${lines === 1 ? "" : "s"}`;
        }
    }

    /**
     * Final line i's element, if it's loaded.
     * @param {number} i
     * @returns {Element | null}
     */
    line(i) {
        const b = Math.floor(i / BLOCK_LINES);
        return i >= this.dropped && this.loaded.has(b) ? this.blocks[b].children[i - this.start(b)] ?? null : null;
    }

    /**
     * Block b's first line kept.
     * @param {number} b
     */
    start(b) {
        return Math.max(b * BLOCK_LINES, this.dropped);
    }

    /**
     * Whether block b has lines to load: some kept, not loaded, that can be.
     * @param {number} b
     */
    loadable(b) {
        return !this.loaded.has(b) && !this.lost && this.start(b) < this.end(b);
    }

    /**
     * Block b's end: the line after its last.
     * @param {number} b
     */
    end(b) {
        return Math.min(this.total, (b + 1) * BLOCK_LINES);
    }

    /** Which blocks are near the view. */
    near() {
        return this.el.hidden || this.el.classList.contains("collapsed") ? [] : nearView(this.blocks, this.first);
    }

    /**
     * The server no longer keeps its first lines, up to line from: they go,
     * for a line saying so.
     * @param {number} from
     */
    drop(from) {
        if (from <= this.dropped) return;
        this.dropped = from;
        const first = Math.floor(from / BLOCK_LINES);
        for (let b = this.first; b < Math.min(first, this.blocks.length); b++) {
            const group = this.blocks[b].parentElement;
            this.blocks[b].remove();
            if (!group?.children.length) group?.remove();
            delete this.blocks[b];
            this.loaded.delete(b);
        }
        this.first = first;
        // A block that lost only its first lines is loaded again, as its lines
        // are found by their place in it; and it's only as tall as those kept.
        this.unload(first);
        if (first < this.blocks.length) this.place(first);
        this.drawNote();
    }

    /**
     * Its lines not loaded can't be, for why: they go, and those loaded
     * stay.
     * @param {string} why
     */
    lose(why) {
        this.lost = why;
        for (let b = this.first; b < this.blocks.length; b++) this.place(b);
        this.drawNote();
    }

    drawNote() {
        const n = this.dropped;
        this.noteEl.textContent = this.lost || (n ? `${n.toLocaleString()} line${n === 1 ? " is" : "s are"} no longer kept.` : "");
        this.noteEl.hidden = !this.noteEl.textContent;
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
        const first = Math.floor(this.total / BLOCK_LINES);
        // A block with lines skipped no longer holds all it can.
        if (from > this.total) this.unload(first);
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
        const all = this.squeeze();
        for (let b = all ? this.first : Math.max(first, this.first); b < this.blocks.length; b++) this.place(b);
    }

    /**
     * Has more of its blocks squeezed, and by more, if it's grown too tall, by a
     * tenth so that it's not all the time. Returns whether it did.
     */
    squeeze() {
        const max = MAX_CELL_HEIGHT / lineHeight();
        const before = () => Math.max(0, this.tail * BLOCK_LINES - this.dropped); // lines kept, before the tail
        const height = before() * this.scale + this.total - this.dropped - before();
        if (height < max * 1.1) return false;
        this.tail = Math.ceil((this.total - max / 2) / BLOCK_LINES);
        this.scale = max / 2 / before();
        return true;
    }

    /**
     * Shows block b's lines, which the server sent.
     * @param {number} b
     * @param {Line[]} lines
     */
    fill(b, lines) {
        const block = this.blocks[b];
        // Lines that came meanwhile make them too few: asked for again.
        const start = this.start(b);
        if (!block || b < this.first || this.loaded.has(b) || start + lines.length < this.end(b)) return;
        block.replaceChildren(...lines.map((line, k) => this.lineEl(line, start + k)));
        block.style.height = "";
        this.loaded.add(b);
    }

    /**
     * Lets block b go, keeping its place.
     * @param {number} b
     */
    unload(b) {
        const block = this.blocks[b];
        if (!this.loaded.has(b) || this.lost) return;
        const height = block.children.length === BLOCK_LINES && block.getBoundingClientRect().height;
        if (height) block.dataset.height = String(height / lineHeight());
        block.replaceChildren();
        this.loaded.delete(b);
        this.place(b);
    }

    /**
     * Gives block b, not loaded, the height its lines would have: as it had
     * when full, or as many lines without wrapping; or less, if it's
     * squeezed. It's in lines, whose size may change (text-size.js).
     * @param {number} b
     */
    place(b) {
        const block = this.blocks[b];
        if (this.loaded.has(b)) return;
        const lines = this.lost ? 0 : Math.max(0, this.end(b) - this.start(b));
        const height = lines === BLOCK_LINES && block.dataset.height ? Number(block.dataset.height) : lines;
        block.style.height = `${b < this.tail ? height * this.scale : height}lh`;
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
        // The prompt its input follows goes before its first line.
        if (this.lead && (i === 0 || i < 0 && this.total === 0)) el.prepend(this.lead);
        return el;
    }

    /** Whether the cursor is at the end of the last line, after some text: where a prompt ("Name: ") leaves it. */
    atPrompt() {
        const last = this.liveLines.at(-1);
        const c = this.cursor;
        return Boolean(last && c && c[0] === this.liveLines.length - 1 && c[1] > 0 && c[1] === [...lineText(last)].length);
    }

    draw() {
        const live = [...this.liveLines];
        this.prompt = this.inline && this.atPrompt() ? live.pop() ?? null : null;
        // The cursor, on a line of its own after a newline, has one to be on.
        const at = this.showCursor && !this.prompt ? this.cursor : null;
        if (at && at[0] === live.length) live.push([]);
        if (this.lead && this.total === 0 && !live.length) live.push([]);
        this.live.replaceChildren(...live.map((line, k) => this.lineEl(line, -1, at?.[0] === k ? at[1] : undefined)));
        // A cell whose only line is the prompt has nothing to show here.
        const shown = this.total + live.length;
        this.el.hidden = shown === 0;
        // A line folded would take as much room as it does.
        if (this.expand && !this.foldable && shown > 1) {
            this.el.classList.add("foldable");
            this.gutter.title = "Collapse output";
        }
    }
}

/**
 * The text of a line's element, with its newline.
 * @param {Element} el
 */
const elText = (el) => el.textContent + (el.classList.contains("continues") ? "" : "\n");

export class OutputView {
    /**
     * @param {object} opts
     * @param {boolean} opts.isShell output of the shell, between commands
     * @param {string} opts.dir the directory it ran in, for relative paths in it
     * @param {(cell: number, from: number, to: number) => Promise<Line[] | string>} opts.range
     *     a cell's final lines, from the server; or why not
     * @param {(change: () => void) => void} opts.steady makes a change to how tall it is, with what's in view staying put
     * @param {() => void} opts.onRender called after the output changes
     * @param {() => void} opts.onLoad called after lines load, as they're scrolled to
     * @param {() => void} opts.onFold called when the user folds or unfolds a cell
     * @param {() => void} opts.onPrompt called when there's a line in front of the input, or no longer
     */
    constructor({isShell, dir, range, steady, onRender, onLoad, onFold, onPrompt}) {
        this.isShell = isShell;
        this.context = {dir};
        this.range = range;
        this.steady = steady;
        this.onRender = onRender;
        this.onLoad = onLoad;
        this.onFold = () => {
            onFold();
            checkAll();
        };
        this.onPrompt = onPrompt;
        this.el = document.createElement("div");
        this.el.className = "output";
        /** @type {Cell[]} */
        this.cells = [];
        /** @type {Map<number, Cell>} the server's, by their numbers */
        this.numbered = new Map();
        /** @type {Cell | null} rows the program keeps at the bottom, after the cells and not one of them */
        this.footer = null;
        /** @type {Set<Cell>} */
        this.dirty = new Set();
        this.frame = 0;
        /** @type {Screen | null} the program's screen, while it uses the full screen */
        this.screen = null;
        /** Whether it has used it. */
        this.hadScreen = false;
        /**
         * The partial line the program left the cursor after, such as
         * "Name: ", while setInlinePrompt is on. Shown in front of the input,
         * as a terminal would echo typing after it; updated in place.
         */
        this.promptEl = document.createElement("span");
        this.promptEl.className = "prompt-text";
        this.inline = false;
        this.cursor = false;
        this.loading = false;
        this.checkFrame = 0;
        /** @type {Set<OutputView>} what shows the same elsewhere, and gets each update too */
        this.copies = new Set();
        views.set(this.el, this);
    }

    /**
     * Another view of the same output, from here on too: the lines there are,
     * it loads as they're scrolled to.
     * @param {Pick<ConstructorParameters<typeof OutputView>[0], "steady" | "onRender">} on
     */
    copy({steady, onRender}) {
        const copy = new OutputView({
            isShell: this.isShell, dir: this.context.dir, range: this.range, steady, onRender, onLoad() {}, onFold() {}, onPrompt() {},
        });
        for (const cell of [...this.cells, ...this.footer ? [this.footer] : []]) {
            const to = cell === this.footer ? copy.addFooter() : copy.add(cell.n, cell.stream);
            to.copy(cell);
            copy.drawSoon(to);
            if (cell === this.footer) copy.footer = to;
        }
        copy.checkSoon();
        this.copies.add(copy);
        return copy;
    }

    /** Checks which blocks are near the view, soon. */
    checkSoon() {
        this.checkFrame ||= requestAnimationFrame(() => {
            this.checkFrame = 0;
            this.check();
        });
    }

    /**
     * Finds which blocks are near the view, which load their lines, and
     * lets those of the others go.
     */
    check() {
        // What came since it was drawn may show a cell that had nothing to.
        if (this.dirty.size) this.flush();
        const shown = this.el.isConnected && nearView([this.el]).length > 0;
        // Of what may be thousands of cells, only those near the view are
        // measured; and all of them before any changes, or the browser would
        // lay it all out again for each.
        const cells = shown ? this.cells.filter((c) => !c.el.hidden) : [];
        const blocks = nearView(cells.map((c) => c.el)).flatMap((i) => cells[i].near().map((b) => ({cell: cells[i], b})));
        const near = new Set(blocks.map(({cell, b}) => cell.blocks[b]));
        const gone = this.cells.flatMap((cell) => [...cell.loaded].filter((b) => !near.has(cell.blocks[b])).map((b) => ({cell, b})));
        if (gone.length) this.steady(() => gone.forEach(({cell, b}) => cell.unload(b)));
        this.load(blocks);
    }

    /**
     * Loads the block near the view that's nearest its middle, of those that
     * aren't loaded; then, as that moved the others, finds which are near
     * again, and so on.
     * @param {{cell: Cell, b: number}[]} near blocks: a cell, and which of its
     */
    async load(near) {
        if (this.loading) return;
        const middle = innerHeight / 2;
        /** @type {{cell: Cell, b: number} | null} */
        let next = null;
        let distance = Infinity;
        for (const {cell, b} of near) {
            if (!cell.loadable(b)) continue;
            const box = cell.blocks[b].getBoundingClientRect();
            const d = Math.max(0, box.top - middle, middle - box.bottom);
            if (d < distance) [next, distance] = [{cell, b}, d];
        }
        if (!next) return;
        const {cell, b} = next;
        this.loading = true;
        const got = await this.range(cell.n, cell.start(b), cell.end(b));
        this.loading = false;
        if (typeof got === "string") {
            cell.lose(got);
        } else {
            this.steady(() => cell.fill(b, got));
            this.onLoad();
        }
        this.check();
    }

    /**
     * All of its text, from the server.
     * @returns {Promise<{text: string, why: string}>} why some isn't there, if it isn't
     */
    async allText() {
        this.flush();
        let text = "";
        let why = "";
        for (const cell of this.cells) {
            if (cell.el.hidden) continue;
            /** @type {string[]} */
            let lines = [];
            if (cell.total) {
                // The client's own are all here; else, if the server's are gone, what's loaded.
                const got = cell.n < 0 ? null : await this.range(cell.n, cell.dropped, cell.total);
                if (cell.dropped) why ||= cell.noteEl.textContent ?? "";
                if (got === null || typeof got === "string") {
                    why ||= got ?? "";
                    lines = [...cell.final.querySelectorAll(".block .line")].map(elText);
                } else {
                    lines = got.map((l) => lineText(l) + (continues(l) ? "" : "\n"));
                    if (cell.lead && lines.length && !cell.dropped) lines[0] = (cell.lead.textContent ?? "") + lines[0];
                }
            }
            lines.push(...[...cell.live.children].map(elText));
            text += lines.join("");
        }
        return {text, why};
    }

    /**
     * Where a line is: its element, if it's loaded; else what stands in for
     * it, its block or its cell.
     * @param {number} n the cell's number
     * @param {number} line a final line's number, or after them, a live line's
     * @returns {{el: Element, loaded: boolean} | null} null if there's no such cell
     */
    locate(n, line) {
        const cell = this.cell(n);
        if (!cell) return null;
        const el = line < cell.total ? cell.line(line) : cell.live.children[line - cell.total] ?? null;
        if (el) return {el, loaded: true};
        if (line < cell.dropped) return {el: cell.noteEl, loaded: false};
        return {el: cell.blocks[Math.floor(line / BLOCK_LINES)] ?? cell.el, loaded: false};
    }

    /** @param {number} n its number */
    cell(n) {
        return this.numbered.get(n);
    }

    get empty() {
        return this.cells.every((c) => c.el.hidden);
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

    /** Its console has gone: nothing more is loaded for it. */
    dispose() {
        viewsNear.delete(this);
        this.screen?.dispose();
    }

    /** @param {boolean} collapsed */
    setCollapsed(collapsed) {
        for (const c of this.foldable) c.setCollapsed(collapsed);
        // Folding moves the output of the commands after this one too.
        checkAll();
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
     * lines, its footer, or output for the full screen.
     * @param {Extract<Update, {type: "cell" | "lines" | "dropped" | "live" | "footer" | "output"}>} u
     */
    apply(u) {
        for (const copy of this.copies) copy.apply(u);
        if (u.type === "output") {
            if (u.stream !== "stdin") this.screen?.write(u.data);
            return;
        }
        if (u.type === "cell") {
            const known = this.cell(u.cell);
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
            this.drawSoon(cell); // to be hidden, if nothing follows
            return;
        }
        const cell = u.type === "footer" ? this.footer ??= this.addFooter() : this.cell(u.cell);
        if (!cell) return;
        if (u.type === "footer") {
            cell.liveLines = u.content ?? [];
        } else if (u.type === "lines") {
            cell.addLines(u.from, u.content ?? []);
            this.checkSoon();
        } else if (u.type === "dropped") {
            cell.drop(u.from);
            this.checkSoon();
        } else {
            cell.liveLines = u.content ?? [];
            cell.cursor = u.cursor;
        }
        this.drawSoon(cell);
    }

    /** @param {Cell} cell */
    drawSoon(cell) {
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
        const cell = new Cell(n, stream, this.isShell, this.onFold, this.context);
        cell.inline = this.inline;
        cell.showCursor = this.cursor && (stream === "stdout" || stream === "stdin");
        this.cells.push(cell);
        if (n >= 0) this.numbered.set(n, cell);
        this.el.insertBefore(cell.el, this.footer?.el ?? null);
        this.dirty.add(cell);
        return cell;
    }

    addFooter() {
        const cell = new Cell(-1, "stdout", this.isShell, this.onFold, this.context);
        cell.el.classList.add("footer");
        this.el.appendChild(cell.el);
        return cell;
    }

    /**
     * A note of the client's own, such as what the server says went wrong.
     * @param {string} text
     */
    note(text) {
        for (const copy of this.copies) copy.note(text);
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
     * @param {{cols: number, rows: number}} [size] the terminal's
     */
    setFullScreen(on, size = {cols: 80, rows: 24}) {
        if (on === Boolean(this.screen)) return;
        if (on) {
            this.hadScreen = true;
            this.screen = new Screen(size);
            this.el.appendChild(this.screen.el);
        } else {
            this.screen?.dispose();
            this.screen = null;
        }
        this.el.classList.toggle("full-screen", on);
        this.onRender();
    }

    /** @param {number} cols @param {number} rows the terminal's */
    resize(cols, rows) {
        this.screen?.resize(cols, rows);
    }

    /** The line in front of the input, while there is one. */
    promptText() {
        return this.promptEl.textContent ?? "";
    }

    /** Draws what changed, now. */
    flush() {
        cancelAnimationFrame(this.frame);
        this.frame = 0;
        for (const cell of this.dirty) cell.draw();
        this.dirty.clear();
        const prompt = this.cells.at(-1)?.prompt;
        const had = this.promptText();
        this.promptEl.replaceChildren();
        if (prompt) appendLine(prompt, this.promptEl, this.context);
        if (Boolean(had) !== Boolean(this.promptText())) this.onPrompt();
        this.onRender();
    }
}
