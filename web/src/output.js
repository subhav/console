/**
 * The output of one command, as DOM that it updates itself.
 *
 * Output arrives as many small messages, so this doesn't go through Lit:
 * text is fed to an incremental Renderer, lines that become final are added
 * to the DOM once, in blocks, and the few live lines are redrawn at most once
 * per animation frame.
 *
 * A very long output keeps the last LIMIT lines of each stream chunk, after a
 * note saying how many it dropped. Scrolled to, the note gives way to them,
 * STEP at a time, drawn again from the output the server keeps. Blocks use
 * content-visibility so the browser skips layout and paint for those
 * scrolled out of view.
 *
 * @typedef {import("./protocol").Stream} Stream
 * @typedef {import("./ansi.js").Line} Line
 * @typedef {{output: {stream: Stream, data: string}[], end: number}} Kept
 *     a command's output from a byte on, as the server kept it, and the
 *     byte it ends at
 */
import {Renderer, styleToCSS, linkTarget} from "./ansi.js";
import {recognize, annotate} from "./recognize.js";
import {Screen} from "./screen.js";

const BLOCK_LINES = 200;
const LINE_HEIGHT = 13 * 1.45; // px, from app.css
const LIMIT = 10000;
const STEP = 2000;
/** How often a flood of output is drawn: more lines come than could be. */
const FLOOD_MS = 250;

/**
 * @param {Line} line
 * @param {Node} parent
 * @param {import("./recognize.js").Context} context
 * @param {number} [caret] the column to show the program's cursor at
 */
function appendLine(line, parent, context, caret) {
    const found = recognize(line.map((s) => s.text).join(""), context);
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
const CARET = {text: "", style: {}};

/**
 * A line's pieces with the cursor among them at a column, after spaces to
 * it if the line is shorter.
 * @param {{span: import("./ansi.js").Span, parts: import("./recognize.js").Part[]}[]} pieces
 * @param {number} col
 */
function withCaret(pieces, col) {
    /** @type {typeof pieces} */
    const out = [];
    let pos = 0;
    let placed = false;
    for (const p of pieces) {
        const end = pos + p.span.text.length;
        if (!placed && col < end) {
            const cut = col - pos;
            if (cut > 0) out.push({span: {...p.span, text: p.span.text.slice(0, cut)}, parts: p.parts});
            out.push({span: CARET, parts: []});
            out.push({span: {...p.span, text: p.span.text.slice(cut)}, parts: p.parts});
            placed = true;
        } else {
            out.push(p);
        }
        pos = end;
    }
    if (!placed) {
        if (col > pos) out.push({span: {text: " ".repeat(col - pos), style: {}}, parts: []});
        out.push({span: CARET, parts: []});
    }
    return out;
}

/**
 * @param {import("./ansi.js").Span} span
 * @param {Node} parent
 */
function appendSpan(span, parent) {
    const css = styleToCSS(span.style);
    const link = span.style.link;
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

/** A run of output from one stream, shown as one cell. */
class Chunk {
    /**
     * @param {Stream} stream
     * @param {boolean} isShell output of the shell itself, not a command
     * @param {number} rows
     * @param {() => void} onFold called when the user folds or unfolds it
     * @param {import("./recognize.js").Context} context
     */
    constructor(stream, isShell, rows, onFold, context) {
        this.stream = stream;
        this.context = context;
        // Paged output comes through a pipe, not the terminal, so nothing
        // goes back to change a finished line.
        this.renderer = new Renderer(stream === "pager" ? 1 : rows);
        /** Where its output starts in the command's: see OutputView.received. */
        this.start = 0;
        /** @type {Renderer | null} the renderer's state at the start, if not new */
        this.initial = null;

        this.el = document.createElement("div");
        this.el.className = `cell ${stream}${isShell ? " shell" : ""}`;
        const gutter = document.createElement("span");
        gutter.className = "gutter";
        gutter.textContent = stream === "stderr" ? "⨯" : stream === "stdin" ? "›" : isShell ? "" : "‹";
        const body = document.createElement("div");
        body.className = "body";
        /** @type {HTMLElement | null} says lines were dropped, once they are */
        this.note = null;
        this.final = document.createElement("div");
        this.live = document.createElement("div");
        body.append(this.final, this.live);
        this.el.append(gutter, body);
        this.gutter = gutter;
        if (!isShell) {
            // Clicking the gutter folds the output into a chip; the chip
            // unfolds it. (Once there's more than a line: see flush.)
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

        /** How many final lines to keep. */
        this.limit = LIMIT;
        /** Final lines shown, and dropped before them. */
        this.lines = 0;
        this.omitted = 0;
        /** Show the cursor's line as the input's prompt instead of here. */
        this.inline = false;
        /** @type {Line | null} the line shown as the prompt, if inline */
        this.prompt = null;
        /** Show the program's cursor: it reads keys, and this is its last chunk. */
        this.cursor = false;
        /**
         * Its cursor's line went to the next chunk, input, as that input's
         * prompt: as a terminal shows it, "Name: " and what was typed after.
         */
        this.gave = false;
        /** @type {HTMLElement | null} the prompt a stdin chunk was given */
        this.lead = null;
        /** @type {HTMLElement | null} block being filled */
        this.block = null;
        this.blockLines = 0;
    }

    /** Shows it as a terminal's: typing and output together. Stays so. */
    markInteractive() {
        if (this.el.classList.contains("interactive")) return;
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
            const lines = this.omitted + this.lines + this.renderer.liveLines().length;
            this.expand.title = `Show ${lines.toLocaleString()} line${lines === 1 ? "" : "s"}`;
        }
    }

    /** @param {string} data */
    write(data) {
        this.renderer.write(data);
        if (this.renderer.final.length > 2 * this.limit) this.trim();
    }

    /**
     * Drops lines that would be dropped as soon as shown, unseen: once more
     * are waiting than it keeps, all those shown, and those waiting past
     * the limit.
     */
    trim() {
        const over = this.renderer.final.length - this.limit;
        if (over <= 0) return;
        this.final.replaceChildren();
        this.block = null;
        this.omit(this.lines + over);
        this.lines = 0;
        this.renderer.drop(over);
    }

    flush() {
        this.trim();
        for (const line of this.renderer.takeFinal()) this.addLine(line);
        // Keep to the limit by whole blocks.
        for (let first = /** @type {HTMLElement | null} */ (this.final.firstElementChild);
            first && first !== this.block && this.lines - Number(first.dataset.lines) >= this.limit;
            first = /** @type {HTMLElement | null} */ (this.final.firstElementChild)) {
            first.remove();
            this.lines -= Number(first.dataset.lines);
            this.omit(Number(first.dataset.lines));
        }
        if (this.omitted) this.showNote();

        const live = this.renderer.liveLines();
        this.prompt = (this.inline || this.gave) && this.renderer.atPrompt() ? live.pop() ?? null : null;
        this.live.replaceChildren();
        // Goes before the first line, final or not; addLine moves it there.
        if (this.lead && !this.lead.parentElement?.classList.contains("block")) this.live.appendChild(this.lead);
        // The cursor, on a line of its own after a newline, has one to be on.
        const at = this.cursor && !this.prompt ? this.renderer.cursor() : null;
        if (at && at.row === live.length) live.push([]);
        live.forEach((line, k) => {
            if (k) this.live.appendChild(document.createTextNode("\n"));
            appendLine(line, this.live, this.context, at?.row === k ? at.col : undefined);
        });
        // A chunk whose only line is the prompt has nothing to show here.
        const shown = this.omitted + this.lines + live.length;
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
     * The text it shows, collapsed or not, with a line saying if lines were
     * dropped.
     */
    text() {
        const note = this.note ? `${this.note.textContent}\n` : "";
        const live = this.live.textContent ?? "";
        return `${note}${this.final.textContent}${live}${live ? "\n" : ""}`;
    }

    /** @param {number} n */
    omit(n) {
        this.omitted += n;
    }

    /** Says how many lines it dropped. */
    showNote() {
        if (!this.note) {
            this.note = document.createElement("div");
            this.note.className = "omitted";
            this.final.before(this.note);
        }
        this.note.textContent = `… ${this.omitted.toLocaleString()} earlier lines`;
    }

    /**
     * Shows lines it dropped, the last of them, before those it shows.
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
     * @param {number} [opts.rows] terminal height: how many lines programs can redraw
     * @param {() => void} [opts.onRender] called after the DOM changes
     * @param {() => void} [opts.onFold] called when the user folds or unfolds a chunk
     * @param {string} [opts.dir] the directory it ran in, for relative paths in it
     * @param {(from: number) => Promise<Kept | string>} [opts.kept] the output the
     *     server kept, from the byte from on; or why it has none
     */
    constructor({isShell = false, rows = 24, onRender = () => {}, onFold = () => {}, dir = "", kept = async () => "No output is kept."} = {}) {
        this.isShell = isShell;
        this.context = {dir};
        this.rows = rows;
        this.onRender = onRender;
        this.onFold = onFold;
        this.el = document.createElement("div");
        this.el.className = "output";
        /** @type {Chunk[]} */
        this.chunks = [];
        /** @type {Set<Chunk>} */
        this.dirty = new Set();
        this.frame = 0;
        this.timer = 0;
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
        this.interactive = false;
        /** Whether a form feed ended the last chunk: the next starts a page. */
        this.newPage = false;
        this.kept = kept;
        /**
         * How much output it was sent, in characters, but for what went to
         * the full screen: as much as the server keeps. Each chunk's output is
         * from its start to the next's.
         */
        this.received = 0;
        /** The output the server kept, as far as fetched, and where that ends (in bytes). */
        this.fetched = {text: "", end: 0};
        /** Loading lines that chunks dropped, one chunk at a time: see showEarlier. */
        this.loading = Promise.resolve("");
        this.notes = new IntersectionObserver((entries) => {
            for (const e of entries) {
                const chunk = this.chunks.find((c) => c.note === e.target);
                if (e.isIntersecting && chunk) this.showEarlier(chunk, STEP);
            }
        });
        /** How the program wants keys and pastes sent, as it last said. */
        this.keys = {appCursor: false, bracketedPaste: false};
    }

    /** The line in front of the input, while there is one. */
    promptText() {
        return this.promptEl.textContent ?? "";
    }

    /** All of its text, as shown, in order. */
    text() {
        this.flush();
        return this.chunks.filter((c) => !c.el.hidden).map((c) => c.text()).join("");
    }

    /** How many lines it dropped, of those it was sent. */
    get omitted() {
        return this.chunks.reduce((n, c) => n + c.omitted, 0);
    }

    /**
     * Shows all the lines it dropped.
     * @returns {Promise<string>} once shown, ""; else why not
     */
    async showAll() {
        for (const c of this.chunks) {
            const why = await this.showEarlier(c, Infinity);
            if (why) return why;
        }
        return "";
    }

    /**
     * Shows up to n more of the lines chunk dropped, drawn again from the
     * output the server kept, keeping the view where it is.
     * @param {Chunk} chunk
     * @param {number} n
     * @returns {Promise<string>} once shown, ""; else why not
     */
    showEarlier(chunk, n) {
        this.loading = this.loading.then(async () => {
            if (!chunk.omitted) return "";
            const end = this.chunks[this.chunks.indexOf(chunk) + 1]?.start ?? this.received;
            while (this.fetched.text.length < end) {
                const got = await this.kept(this.fetched.end);
                if (typeof got === "string" || got.end === this.fetched.end) {
                    const why = typeof got === "string" ? got : "The rest of this output isn't kept.";
                    if (chunk.note) {
                        chunk.note.textContent += `: ${why}`;
                        this.notes.unobserve(chunk.note);
                    }
                    return why;
                }
                this.fetched = {text: this.fetched.text + got.output.map((p) => p.data).join(""), end: got.end};
            }
            const r = chunk.initial?.copy() ?? new Renderer(chunk.renderer.rows);
            r.write(this.fetched.text.slice(chunk.start, end));
            r.final.length = Math.min(r.final.length, chunk.omitted);
            r.drop(Math.max(0, chunk.omitted - n));
            const lines = r.takeFinal();
            const anchor = chunk.final.firstElementChild;
            const top = anchor?.getBoundingClientRect().top ?? 0;
            const note = chunk.note;
            chunk.prepend(lines);
            // Where the browser doesn't keep the view where it was, as
            // scrolled to the top, keep it.
            const cells = this.el.closest(".cells");
            if (anchor && cells) cells.scrollTop += anchor.getBoundingClientRect().top - top;
            // A note still in view gives way to more.
            if (note) this.notes.unobserve(note);
            if (chunk.note) this.notes.observe(chunk.note);
            this.onRender();
            return "";
        });
        return this.loading;
    }

    /** Chunks that show something, which can be folded. */
    get foldable() {
        return this.chunks.filter((c) => !c.el.hidden && c.foldable);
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
        const last = this.chunks.at(-1);
        if (last) {
            last.inline = on;
            this.dirty.add(last);
            this.flush();
        }
    }

    /**
     * @param {Stream} stream
     * @param {string} data
     */
    append(stream, data) {
        if (this.screen) {
            if (stream !== "stdin") this.screen.write(data);
            return;
        }
        // A form feed starts a new page, as on a printer: here, a new chunk.
        // (A terminal, with no pages, moves down a line.)
        if (data.includes("\f")) {
            data.split("\f").forEach((page, i) => {
                if (i > 0) {
                    this.received++;
                    this.newPage = this.chunks.length > 0;
                }
                if (page) this.append(stream, page);
            });
            return;
        }
        let chunk = this.chunks.at(-1);
        if (!chunk || chunk.stream !== stream || this.newPage) {
            if (chunk?.inline) {
                // Only the last chunk can hold the prompt.
                chunk.inline = false;
                this.dirty.add(chunk);
            }
            const lead = stream === "stdin" ? this.give() : null;
            if (chunk?.cursor) {
                chunk.cursor = false;
                this.dirty.add(chunk);
            }
            chunk = new Chunk(stream, this.isShell, this.rows, () => this.onFold(), this.context);
            chunk.inline = this.inline;
            chunk.cursor = this.cursor && (stream === "stdout" || stream === "stdin");
            if (this.interactive && stream === "stdout") chunk.markInteractive();
            chunk.lead = lead;
            chunk.start = this.received;
            chunk.el.classList.toggle("page", this.newPage);
            this.newPage = false;
            this.chunks.push(chunk);
            this.el.appendChild(chunk.el);
        }
        chunk.write(data);
        this.received += data.length;
        this.dirty.add(chunk);
        if (this.frame || this.timer) return;
        if (chunk.renderer.final.length > BLOCK_LINES) {
            this.timer = setTimeout(() => this.flush(), FLOOD_MS);
        } else {
            this.frame = requestAnimationFrame(() => this.flush());
        }
    }

    /**
     * Takes the line the last chunk's cursor is at the end of, such as
     * "Name: ", to show in front of what's typed next.
     * @returns {HTMLElement | null} the line, in its stream's style
     */
    give() {
        const last = this.chunks.at(-1);
        if (!last || last.stream === "stdin" || last.stream === "pager" || !last.renderer.atPrompt()) return null;
        last.gave = true;
        last.flush();
        this.dirty.delete(last);
        if (!last.prompt) return null;
        const el = document.createElement("span");
        el.className = `lead ${last.stream}`;
        appendLine(last.prompt, el, this.context);
        return el;
    }

    /**
     * Starts a new chunk of stdout at the cursor's line, as a program starts
     * or stops showing what's typed itself: only what it wrote meanwhile is a
     * terminal's (an apt's "[Y/n] " on), not what came before or after.
     */
    splitAtCursor() {
        const last = this.chunks.at(-1);
        if (last?.stream !== "stdout") return;
        const r = last.renderer;
        if (last.lines + last.omitted + r.final.length + r.row === 0) return; // nothing before it
        const next = new Chunk("stdout", this.isShell, this.rows, () => this.onFold(), this.context);
        next.renderer = r.split();
        next.initial = next.renderer.copy();
        next.start = this.received;
        next.inline = last.inline;
        next.cursor = last.cursor;
        last.inline = last.cursor = false;
        this.chunks.push(next);
        this.el.appendChild(next.el);
        this.dirty.add(last);
        this.dirty.add(next);
        this.flush();
    }

    /**
     * Whether to show the program's cursor in its output: while it reads
     * keys. Interactive: it shows what's typed itself (echo is off), so
     * what it writes meanwhile is a terminal's, typing and all.
     * @param {boolean} on
     * @param {boolean} [interactive]
     */
    setCursor(on, interactive = false) {
        const was = this.interactive;
        this.interactive = on && interactive;
        if (this.interactive !== was) this.splitAtCursor();
        const last = this.chunks.at(-1);
        if (this.interactive && last?.stream === "stdout") last.markInteractive();
        if (on === this.cursor) return;
        this.cursor = on;
        if (last && (last.stream === "stdout" || last.stream === "stdin")) {
            last.cursor = on;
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
            this.screen = new Screen({appCursor: this.keys.appCursor});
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
        clearTimeout(this.timer);
        this.frame = this.timer = 0;
        for (const chunk of this.dirty) {
            const note = chunk.note;
            chunk.flush();
            if (chunk.note && !note) this.notes.observe(chunk.note);
        }
        this.dirty.clear();
        const prompt = this.chunks.at(-1)?.prompt;
        this.promptEl.replaceChildren();
        if (prompt) appendLine(prompt, this.promptEl, this.context);
        this.onRender();
    }
}
