/**
 * Draws Markdown, as an agent writes it: safely, as whatever's in it that
 * isn't Markdown, such as HTML, is only text, and a link that isn't to a web
 * page is only its words. A picture that's on the web is a link, as getting
 * it would tell whoever has it that it was looked at, and what's in its address.
 */
import {html, nothing} from "lit";
import {lexer} from "@vendor/marked";
import {linkTarget} from "./style.js";

/** @typedef {import("marked").Token} Token */

/**
 * @param {string} text
 * @param {(code: string, language: string) => unknown} drawCode draws a block of code
 */
export function markdown(text, drawCode) {
    /** @param {Token[]} [tokens] @returns {unknown} */
    const all = (tokens = []) => tokens.map(one);
    /** @param {Token} token @returns {unknown} */
    const one = (token) => {
        const t = /** @type {import("marked").MarkedToken} */ (token);
        switch (t.type) {
            case "space": case "def": return nothing;
            case "paragraph": return html`<p>${all(t.tokens)}</p>`;
            case "heading": return html`<h4>${all(t.tokens)}</h4>`;
            case "code": return drawCode(t.text, (t.lang ?? "").split(/\s/)[0]);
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
            case "codespan": return html`<code>${t.text}</code>`;
            case "br": return html`<br>`;
            case "link": {
                const target = linkTarget(t.href);
                return target?.kind === "web" ? html`<a class="link web" href=${target.href} title=${target.href} target="_blank" rel="noopener noreferrer">${all(t.tokens)}</a>` : all(t.tokens);
            }
            case "image": {
                const target = linkTarget(t.href);
                return target?.kind === "web" ? html`<a class="link web" href=${target.href} title=${target.href} target="_blank" rel="noopener noreferrer">${t.text || target.href}</a>` : t.raw;
            }
            case "text": return "tokens" in t && t.tokens ? all(t.tokens) : t.text;
            case "escape": return t.text;
            default: return token.raw;
        }
    };
    return all(lexer(text));
}
