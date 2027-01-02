/**
 * Draws Markdown, as an agent writes it: safely, as whatever's in it that
 * isn't Markdown, such as HTML, is only text, and a link that isn't to a web
 * page or a file is only its words. A picture that's on the web is a link, as getting
 * it would tell whoever has it that it was looked at, and what's in its address.
 */
import {html, nothing} from "lit";
import {lexer} from "@vendor/marked";
import {fileAt, positioned} from "../console/opening.js";
import {linkTarget} from "../console/style.js";

/** @typedef {import("marked").Token} Token */

/**
 * @param {string} text
 * @param {object} how
 * @param {(code: string, language: string) => unknown} how.block draws a block of code
 * @param {(href: string) => string | null} how.file the file a link is to, as a file:// link
 * @param {(code: string) => string | null} how.named the file that code in a line names
 * @param {(text: string) => unknown} how.words draws words, which may have some too
 */
export function markdown(text, {block, file, named, words}) {
    /** @param {Token[]} [tokens] @returns {unknown} */
    const all = (tokens = []) => tokens.map(one);
    /** @param {Token} token @returns {unknown} */
    const one = (token) => {
        const t = /** @type {import("marked").MarkedToken} */ (token);
        switch (t.type) {
            case "space": case "def": return nothing;
            case "paragraph": return html`<p>${all(t.tokens)}</p>`;
            case "heading": return html`<h4>${all(t.tokens)}</h4>`;
            case "code": return block(t.text, (t.lang ?? "").split(/\s/)[0]);
            case "blockquote": return html`<blockquote>${all(t.tokens)}</blockquote>`;
            case "hr": return html`<hr>`;
            case "list": {
                const items = t.items.map((i) => html`<li>${all(i.tokens)}</li>`);
                return t.ordered ? html`<ol start=${t.start || 1}>${items}</ol>` : html`<ul>${items}</ul>`;
            }
            case "checkbox": return t.checked ? "☑ " : "☐ ";
            case "table": return html`<div class="table"><table>
                <tr>${t.header.map((c) => html`<th>${all(c.tokens)}</th>`)}</tr>
                ${t.rows.map((row) => html`<tr>${row.map((c) => html`<td>${all(c.tokens)}</td>`)}</tr>`)}
            </table></div>`;
            case "strong": return html`<strong>${all(t.tokens)}</strong>`;
            case "em": return html`<em>${all(t.tokens)}</em>`;
            case "del": return html`<del>${all(t.tokens)}</del>`;
            case "codespan": {
                const code = html`<code>${t.text}</code>`, uri = named(t.text);
                return uri ? fileLink(uri, code) : code;
            }
            case "br": return html`<br>`;
            case "link": {
                const target = linkTarget(t.href);
                return target?.kind === "web" ? html`<a class="link web" href=${target.href} title=${target.href} target="_blank" rel="noopener noreferrer">${all(t.tokens)}</a>` : toFile(t.href, t.tokens);
            }
            case "image": {
                const target = linkTarget(t.href);
                return target?.kind === "web" ? html`<a class="link web" href=${target.href} title=${target.href} target="_blank" rel="noopener noreferrer">${t.text || target.href}</a>` : t.raw;
            }
            case "text": return "tokens" in t && t.tokens ? all(t.tokens) : words(t.text);
            case "escape": return t.text;
            default: return token.raw;
        }
    };
    /** @param {string} href @param {Token[]} tokens */
    const toFile = (href, tokens) => {
        const uri = file(href);
        // Not a link within it, too.
        return uri ? fileLink(uri, tokens.map((t) => t.type === "codespan" ? html`<code>${t.text}</code>` : t.type === "text" ? t.text : one(t))) : all(tokens);
    };
    return all(lexer(text));
}

/** @param {string} uri a file:// link @param {unknown} content */
export const fileLink = (uri, content) => html`<a class="link file" href=${uri} title=${positioned(fileAt(uri))}>${content}</a>`;
