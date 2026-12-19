/**
 * The output of one command, as DOM that it updates itself.
 *
 * The server renders output into cells of lines (see
 * cmd/console/session/output.go): final lines, sent once, and the few live
 * lines at the end of the last cell, with the program's cursor, sent as
 * they change. This draws them: final lines in blocks, only those near the
 * view (asking the server for those it didn't send, or that went), and live
 * lines at most once per animation frame.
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
/**
 * How tall a cell's blocks that aren't loaded can make it, in px: past
 * that, they're shorter than their lines would be. (Chromium can't lay out
 * a page taller than 2^25 px, and on some systems crashes trying.)
 */
const MAX_CELL_HEIGHT = 1_000_000;
/** How near the view blocks are loaded, in px. */
const NEAR = 1500;

/**
 * Views whose blocks load as they come near the view, checked as it
 * scrolls. (An IntersectionObserver would cost every frame, for every
 * block.)
 * @type {Set<OutputView>}
 */
const views = new Set();
let checking = 0;
function checkAll() {
    checking ||= requestAnimationFrame(() => {
        checking = 0;
        for (const v of views) v.check();
    });
}
addEventListener("scroll", checkAll, {capture: true, passive: true});
addEventListener("resize", checkAll);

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
     * @param {(block: HTMLElement, b: number) => void} [onBlock] called with each new block
     */
    constructor(n, stream, isShell, onFold, context, onBlock = () => {}) {
        this.n = n;
        this.onBlock = onBlock;
        this.stream = stream;
        this.context = context;

        this.el = document.createElement("div");
        this.el.className = `cell ${stream}${isShell ? " shell" : ""}`;
        const gutter = document.createElement("span");
        gutter.className = "gutter";
        gutter.textContent = stream === "stderr" ? "⨯" : stream === "stdin" ? "›" : isShell ? "" : "‹";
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
        /** The first block with lines kept. */
        this.first = 0;
        /** Why the lines not loaded can't be, once they can't. */
        this.lost = "";
        this.droppedEl = document.createElement("div");
        this.droppedEl.className = "line dropped";
        this.droppedEl.hidden = true;
        this.final.append(this.droppedEl);
        /** How much shorter blocks that aren't loaded are than their lines: see MAX_CELL_HEIGHT. */
        this.scale = 1;
        /** @type {HTMLElement[]} */
        this.blocks = [];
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
        const block = this.blocks[b];
        return i >= this.dropped && block?.dataset.loaded ? block.children[i - this.start(b)] ?? null : null;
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
        const block = this.blocks[b];
        return !block.dataset.loaded && !this.lost && this.start(b) < Math.min(this.total, (b + 1) * BLOCK_LINES);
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
        for (let b = this.first; b < Math.min(first, this.blocks.length); b++) this.blocks[b].remove();
        this.first = first;
        // What's loaded of a block partly gone, from its first, no longer
        // lines up; and it's as tall as only its lines kept.
        this.unload(first);
        if (first < this.blocks.length) this.place(first);
        this.note();
    }

    /**
     * Its lines not loaded can't be, for why: they go, and those loaded
     * stay.
     * @param {string} why
     */
    lose(why) {
        this.lost = why;
        for (let b = this.first; b < this.blocks.length; b++) this.place(b);
        this.note();
    }

    /** Says, in a line first, why lines aren't shown. */
    note() {
        const n = this.dropped;
        this.droppedEl.textContent = this.lost || (n ? `${n.toLocaleString()} line${n === 1 ? " is" : "s are"} no longer kept.` : "");
        this.droppedEl.hidden = !this.droppedEl.textContent;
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
            const block = document.createElement("div");
            block.className = "block";
            if (this.blocks.length * BLOCK_LINES >= from) block.dataset.loaded = "1";
            this.blocks.push(block);
            this.final.appendChild(block);
            this.onBlock(block, this.blocks.length - 1);
        }
        for (let i = Math.max(from, this.total); i < end; i++) {
            const block = this.blocks[Math.floor(i / BLOCK_LINES)];
            if (block.dataset.loaded) block.appendChild(this.lineEl(lines[i - from], i));
        }
        this.total = end;
        // A long cell's blocks shrink, all of them, as it grows.
        const scale = Math.min(1, MAX_CELL_HEIGHT / (end * LINE_HEIGHT));
        const all = scale < this.scale * 0.9;
        if (all) this.scale = scale;
        for (let b = all ? this.first : Math.max(first, this.first); b < this.blocks.length; b++) this.place(b);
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
        if (!block || b < this.first || block.dataset.loaded || start + lines.length < Math.min(this.total, (b + 1) * BLOCK_LINES)) return;
        block.replaceChildren(...lines.map((line, k) => this.lineEl(line, start + k)));
        block.style.height = "";
        block.dataset.loaded = "1";
    }

    /**
     * Lets block b go, keeping its place.
     * @param {number} b
     */
    unload(b) {
        const block = this.blocks[b];
        if (!block?.dataset.loaded || this.lost) return;
        const height = block.getBoundingClientRect().height;
        if (height && block.children.length === BLOCK_LINES) block.dataset.height = String(height);
        block.replaceChildren();
        delete block.dataset.loaded;
        this.place(b);
    }

    /**
     * Gives block b, not loaded, the height its lines would have: as it had
     * when full, or as many lines without wrapping; in a long cell, scaled
     * down.
     * @param {number} b
     */
    place(b) {
        const block = this.blocks[b];
        if (block.dataset.loaded) return;
        const lines = this.lost ? 0 : Math.max(0, Math.min(this.total, (b + 1) * BLOCK_LINES) - this.start(b));
        const height = lines === BLOCK_LINES && block.dataset.height ? Number(block.dataset.height) : lines * LINE_HEIGHT;
        block.style.height = `${height * this.scale}px`;
    }

    /**
     * A line as an element.
     * @param {Line} line
     * @param {number} i its number, or -1 for a live line
     * @param {number} [caret]
     */
    lineEl(line, i, caret) {
        const el = document.createElement("div");
        el.className = "line";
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

    /** Draws its live lines. */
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

export class OutputView {
    /**
     * @param {object} opts
     * @param {boolean} [opts.isShell] output of the shell, between commands
     * @param {() => void} [opts.onRender] called after the output changes
     * @param {() => void} [opts.onLoad] called after lines load, as they're scrolled to
     * @param {() => void} [opts.onFold] called when the user folds or unfolds a cell
     * @param {string} [opts.dir] the directory it ran in, for relative paths in it
     * @param {(cell: number, from: number, to: number) => Promise<Line[] | string>} [opts.range]
     *     a cell's final lines, from the server; or why not
     */
    constructor({isShell = false, onRender = () => {}, onLoad = () => {}, onFold = () => {}, dir = "", range = async () => "No lines are kept."} = {}) {
        this.onLoad = onLoad;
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
        /** @type {Set<HTMLElement>} blocks near the view */
        this.near = new Set();
        /** @type {Set<HTMLElement>} blocks holding lines, or that did when last checked */
        this.held = new Set();
        /** @type {WeakMap<HTMLElement, [Cell, number]>} */
        this.blockOf = new WeakMap();
        this.loading = false;
        this.checkFrame = 0;
        views.add(this);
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
        /** @type {Set<HTMLElement>} */
        const near = new Set();
        const top = -NEAR, bottom = innerHeight + NEAR;
        const r = this.el.getBoundingClientRect();
        if (this.el.isConnected && r.bottom >= top && r.top <= bottom) {
            for (const cell of this.cells) {
                const blocks = cell.blocks;
                if (cell.el.hidden || cell.el.classList.contains("collapsed") || cell.first >= blocks.length) continue;
                // The first block that ends below the top, then those that start above the bottom.
                let lo = cell.first, hi = blocks.length - 1;
                while (lo < hi) {
                    const mid = (lo + hi) >> 1;
                    if (blocks[mid].getBoundingClientRect().bottom < top) lo = mid + 1;
                    else hi = mid;
                }
                for (let b = lo; b < blocks.length; b++) {
                    const box = blocks[b].getBoundingClientRect();
                    if (box.top > bottom) break;
                    if (box.bottom >= top) near.add(blocks[b]);
                }
            }
        }
        for (const block of this.held) {
            if (near.has(block) && block.dataset.loaded) continue;
            const at = this.blockOf.get(block);
            if (!near.has(block)) at?.[0].unload(at[1]);
            this.held.delete(block);
        }
        this.near = near;
        this.load();
    }

    /** The line in front of the input, while there is one. */
    promptText() {
        return this.promptEl.textContent ?? "";
    }

    /**
     * Loads the block near the view that's nearest its middle, of those that
     * aren't loaded; then, as that moved the others, finds which are near
     * again, and so on.
     */
    async load() {
        if (this.loading) return;
        const middle = innerHeight / 2;
        /** @type {HTMLElement | null} */
        let next = null;
        let distance = Infinity;
        for (const block of this.near) {
            const at = this.blockOf.get(block);
            if (!at || !at[0].loadable(at[1])) continue;
            const box = block.getBoundingClientRect();
            const d = Math.max(0, box.top - middle, middle - box.bottom);
            if (d < distance) [next, distance] = [block, d];
        }
        const at = next && this.blockOf.get(next);
        if (!next || !at) return;
        const [cell, b] = at;
        this.loading = true;
        const got = await this.range(cell.n, cell.start(b), Math.min(cell.total, (b + 1) * BLOCK_LINES));
        this.loading = false;
        if (typeof got === "string") {
            cell.lose(got);
        } else {
            cell.fill(b, got);
            if (next.dataset.loaded) this.held.add(next);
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
                if (cell.dropped) why ||= cell.droppedEl.textContent ?? "";
                if (got === null || typeof got === "string") {
                    why ||= got ?? "";
                    lines = [...cell.final.querySelectorAll(".block .line")].map((l) => l.textContent ?? "");
                } else {
                    lines = got.map(lineText);
                    if (cell.lead && lines.length && !cell.dropped) lines[0] = (cell.lead.textContent ?? "") + lines[0];
                }
            }
            lines.push(...[...cell.live.children].map((l) => l.textContent ?? ""));
            text += lines.map((l) => `${l}\n`).join("");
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
        const cell = this.cells.find((c) => c.n === n);
        if (!cell) return null;
        const el = line < cell.total ? cell.line(line) : cell.live.children[line - cell.total] ?? null;
        if (el) return {el, loaded: true};
        if (line < cell.dropped) return {el: cell.droppedEl, loaded: false};
        return {el: cell.blocks[Math.floor(line / BLOCK_LINES)] ?? cell.el, loaded: false};
    }

    /**
     * Whether it has cell n.
     * @param {number} n
     */
    has(n) {
        return this.cells.some((c) => c.n === n);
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
        this.checkSoon();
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
     * @param {Extract<Update, {type: "cell" | "lines" | "dropped" | "live" | "output"}>} u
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
            this.checkSoon();
        } else if (u.type === "dropped") {
            cell.drop(u.from);
            this.checkSoon();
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
        const cell = new Cell(n, stream, this.isShell, () => {
            this.onFold();
            this.checkSoon();
        }, this.context, (block, b) => {
            this.blockOf.set(block, [cell, b]);
            if (block.dataset.loaded) this.held.add(block);
        });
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
        for (const cell of this.dirty) cell.draw();
        this.dirty.clear();
        const prompt = this.cells.at(-1)?.prompt;
        this.promptEl.replaceChildren();
        if (prompt) appendLine(prompt, this.promptEl, this.context);
        this.onRender();
    }
}
