/**
 * The output of one command, as DOM that it updates itself.
 *
 * Output arrives as many small messages, so this doesn't go through Lit:
 * text is fed to an incremental Renderer, lines that become final are added
 * to the DOM once, in blocks, and the few live lines are redrawn at most once
 * per animation frame.
 *
 * Very long outputs keep their first HEAD_LINES and last TAIL_LINES lines in
 * each stream chunk, with a note in between. Blocks use content-visibility so
 * the browser skips layout and paint for those scrolled out of view.
 *
 * @typedef {import("./protocol").Stream} Stream
 * @typedef {import("./ansi.js").Line} Line
 */
import {Renderer, styleToCSS, linkTarget, autolink} from "./ansi.js";
import {recognize} from "./recognize.js";

const BLOCK_LINES = 200;
const LINE_HEIGHT = 19; // px, from app.css (13px * 1.45)
const HEAD_LINES = 1000;
const TAIL_LINES = 10000;
/** Flush synchronously past this many unrendered final lines, so a hidden tab
 * (where animation frames don't run) can't buffer without limit. */
const MAX_UNFLUSHED = 5000;

/**
 * @param {Line} line
 * @param {Node} parent
 */
function appendLine(line, parent) {
    const found = recognize(line.map((s) => s.text).join(""));
    if (found) {
        // The line in an element of its own, to style as what it is.
        const el = document.createElement("span");
        el.className = `${found.kind}${found.level ? ` level-${found.level}` : ""}`;
        parent.appendChild(el);
        parent = el;
    }
    let pos = 0;
    for (const span of autolink(line)) {
        const at = pos;
        pos += span.text.length;
        if (found?.marks.some((m) => m.start < pos && m.end > at)) {
            appendMarked(span, at, found.marks, parent);
        } else {
            appendSpan(span, parent);
        }
    }
}

/**
 * A span split where marks start and end, each marked piece in an element
 * classed for its part.
 * @param {import("./ansi.js").Span} span
 * @param {number} at where the span starts in its line
 * @param {import("./recognize.js").Mark[]} marks
 * @param {Node} parent
 */
function appendMarked(span, at, marks, parent) {
    const end = at + span.text.length;
    let pos = at;
    for (const m of marks) {
        if (m.end <= pos || m.start >= end) continue;
        if (m.start > pos) appendSpan({text: span.text.slice(pos - at, m.start - at), style: span.style}, parent);
        const to = Math.min(m.end, end);
        const el = document.createElement("span");
        el.className = `log-${m.part}`;
        appendSpan({text: span.text.slice(Math.max(m.start, pos) - at, to - at), style: span.style}, el);
        parent.appendChild(el);
        pos = to;
    }
    if (pos < end) appendSpan({text: span.text.slice(pos - at), style: span.style}, parent);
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
     */
    constructor(stream, isShell, rows, onFold) {
        this.stream = stream;
        // Paged output comes through a pipe, not the terminal, so nothing
        // goes back to change a finished line.
        this.renderer = new Renderer(stream === "pager" ? 1 : rows);

        this.el = document.createElement("div");
        this.el.className = `cell ${stream}${isShell ? " shell" : ""}`;
        const gutter = document.createElement("span");
        gutter.className = "gutter";
        gutter.textContent = stream === "stderr" ? "⨯" : stream === "stdin" ? "›" : isShell ? "" : "‹";
        const body = document.createElement("div");
        body.className = "body";
        this.head = document.createElement("div");
        this.note = document.createElement("div");
        this.note.className = "omitted";
        this.note.hidden = true;
        this.tail = document.createElement("div");
        this.live = document.createElement("div");
        body.append(this.head, this.note, this.tail, this.live);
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
            this.expand.className = "expand";
            // Three periods: heavier than an ellipsis, for a button.
            this.expand.textContent = "...";
            this.expand.addEventListener("click", () => {
                this.setCollapsed(false);
                onFold();
            });
            this.el.append(this.expand);
        }

        // Paged output is read only as far as wanted, so it all stays.
        this.headLimit = stream === "pager" ? Infinity : HEAD_LINES;
        this.headLines = 0;
        this.tailLines = 0;
        this.omitted = 0;
        /** Show the cursor's line as the input's prompt instead of here. */
        this.inline = false;
        /** @type {Line | null} the line shown as the prompt, if inline */
        this.prompt = null;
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
            const lines = this.headLines + this.omitted + this.tailLines + this.renderer.liveLines().length;
            this.expand.title = `Show ${lines.toLocaleString()} line${lines === 1 ? "" : "s"}`;
        }
    }

    /** @param {string} data */
    write(data) {
        this.renderer.write(data);
    }

    flush() {
        const lines = this.renderer.takeFinal();
        let i = 0;
        // Fill the head first.
        while (i < lines.length && this.headLines < this.headLimit) {
            this.addLine(lines[i++], this.head);
            this.headLines++;
        }
        // Lines that would be dropped from the tail anyway aren't rendered.
        const skip = Math.max(0, lines.length - i - TAIL_LINES);
        this.omit(skip);
        for (i += skip; i < lines.length; i++) {
            this.addLine(lines[i], this.tail);
            this.tailLines++;
        }
        // Keep the tail to its limit by whole blocks.
        while (this.tailLines - BLOCK_LINES >= TAIL_LINES && this.tail.firstElementChild) {
            this.tail.firstElementChild.remove();
            this.tailLines -= BLOCK_LINES;
            this.omit(BLOCK_LINES);
        }

        const live = this.renderer.liveLines();
        this.prompt = (this.inline || this.gave) && this.renderer.atPrompt() ? live.pop() ?? null : null;
        this.live.replaceChildren();
        // Goes before the first line, final or not; addLine moves it there.
        if (this.lead && !this.lead.parentElement?.classList.contains("block")) this.live.appendChild(this.lead);
        live.forEach((line, k) => {
            if (k) this.live.appendChild(document.createTextNode("\n"));
            appendLine(line, this.live);
        });
        // A chunk whose only line is the prompt has nothing to show here.
        const shown = this.headLines + this.tailLines + this.omitted + live.length;
        this.el.hidden = shown === 0;
        // A line folded would take as much room as it does.
        if (this.expand && !this.foldable && shown > 1) {
            this.el.classList.add("foldable");
            this.gutter.title = "Collapse output";
        }
    }

    /**
     * @param {Line} line
     * @param {HTMLElement} section head or tail
     */
    addLine(line, section) {
        if (!this.block || this.block.parentNode !== section || this.blockLines >= BLOCK_LINES) {
            if (this.block) this.complete(this.block, this.blockLines);
            this.block = document.createElement("div");
            this.block.className = "block";
            section.appendChild(this.block);
            this.blockLines = 0;
        }
        if (this.lead && this.headLines === 0 && this.blockLines === 0) this.block.appendChild(this.lead);
        appendLine(line, this.block);
        // Each final line ends in a newline, so empty lines keep their height.
        this.block.appendChild(document.createTextNode("\n"));
        this.blockLines++;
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
        // Height only: contain-intrinsic-size with one length sets the width
        // too, and a block that wide would widen the whole column.
        block.style.containIntrinsicHeight = `auto ${lines * LINE_HEIGHT}px`;
        block.classList.add("complete");
    }

    /**
     * The text it shows, collapsed or not, with a line saying where lines
     * were dropped.
     */
    text() {
        const note = this.omitted ? `${this.note.textContent}\n` : "";
        const live = this.live.textContent ?? "";
        return `${this.head.textContent}${note}${this.tail.textContent}${live}${live ? "\n" : ""}`;
    }

    /** @param {number} n */
    omit(n) {
        if (n <= 0) return;
        this.omitted += n;
        this.note.hidden = false;
        this.note.textContent = `… ${this.omitted.toLocaleString()} lines not shown …`;
    }
}

export class OutputView {
    /**
     * @param {object} opts
     * @param {boolean} [opts.isShell] output of the shell, between commands
     * @param {number} [opts.rows] terminal height: how many lines programs can redraw
     * @param {() => void} [opts.onRender] called after the DOM changes
     * @param {() => void} [opts.onFold] called when the user folds or unfolds a chunk
     */
    constructor({isShell = false, rows = 24, onRender = () => {}, onFold = () => {}} = {}) {
        this.isShell = isShell;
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
        /** Set while the program uses the alternate screen. */
        this.fullScreen = false;
        this.screenNote = document.createElement("div");
        this.screenNote.className = "cell info";
        this.screenNote.innerHTML = `<span class="gutter"></span><div class="body"></div>`;
        /**
         * The partial line the program left the cursor after, such as
         * "Name: ", while setInlinePrompt is on. Shown in front of the input,
         * as a terminal would echo typing after it; updated in place.
         */
        this.promptEl = document.createElement("span");
        this.promptEl.className = "prompt-text";
        this.inline = false;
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
        if (this.fullScreen) return; // meant for a terminal emulator; not supported yet
        let chunk = this.chunks.at(-1);
        if (!chunk || chunk.stream !== stream) {
            if (chunk?.inline) {
                // Only the last chunk can hold the prompt.
                chunk.inline = false;
                this.dirty.add(chunk);
            }
            const lead = stream === "stdin" ? this.give() : null;
            chunk = new Chunk(stream, this.isShell, this.rows, () => this.onFold());
            chunk.inline = this.inline;
            chunk.lead = lead;
            this.chunks.push(chunk);
            this.el.appendChild(chunk.el);
        }
        chunk.write(data);
        this.dirty.add(chunk);
        if (chunk.renderer.final.length > MAX_UNFLUSHED) {
            this.flush();
        } else if (!this.frame) {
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
        appendLine(last.prompt, el);
        return el;
    }

    /** @param {boolean} on */
    setFullScreen(on) {
        this.fullScreen = on;
        if (on) {
            /** @type {HTMLElement} */ (this.screenNote.querySelector(".body")).textContent =
                "This program uses the full screen, which isn't supported yet. " +
                "Its screen isn't shown; type its quit command (e.g. :q) or press Ctrl-C.";
            this.el.appendChild(this.screenNote);
        } else {
            this.screenNote.remove();
        }
        this.onRender();
    }

    flush() {
        if (this.frame) cancelAnimationFrame(this.frame);
        this.frame = 0;
        for (const chunk of this.dirty) chunk.flush();
        this.dirty.clear();
        const prompt = this.chunks.at(-1)?.prompt;
        this.promptEl.replaceChildren();
        if (prompt) appendLine(prompt, this.promptEl);
        this.onRender();
    }
}
