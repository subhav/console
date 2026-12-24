/**
 * Draws a line of output: its spans, styled, with what's recognized in it
 * (a log level, a file and line) marked, links, and the program's cursor.
 *
 * @typedef {import("./style.js").Line} Line
 * @typedef {import("./style.js").Span} Span
 */
import {styleToCSS, linkTarget, lineText} from "./style.js";
import {recognize, annotate} from "./recognize.js";

/**
 * @param {Line} line
 * @param {Node} parent
 * @param {import("./recognize.js").Context} context
 * @param {number} [caret] the column to show the program's cursor at
 */
export function appendLine(line, parent, context, caret) {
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

/** Stands for the cursor among a line's pieces. */
const CARET = {text: ""};

/**
 * A line's pieces with the cursor among them at a column, after spaces to
 * it if the line is shorter.
 * @param {{span: Span, parts: import("./recognize.js").Part[]}[]} pieces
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
 * @param {Span} span
 * @param {Node} parent
 */
function appendSpan(span, parent) {
    const css = styleToCSS(span.style);
    const link = span.style?.link;
    if (link) {
        // A web link opens in a new tab; a file link, through the server
        // (see ConsoleElement.clickLink). Any other still shows where it goes.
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
