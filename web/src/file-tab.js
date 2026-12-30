/**
 * A file a link in output names, shown beside a browser's tab, in one of
 * its own, where the server can't open it on the user's desktop (see
 * opening.js). The app's window shows it in its side panel (file-panel.js).
 *
 * The console draws it into a blank page it opened, which loads nothing.
 */
import {property} from "./appearance.js";
import {fileAt} from "./opening.js";

/** @typedef {{text: string} | {picture: string} | {error: string}} File the text, or a picture as a blob: address, for who shows it to revoke, or why there's neither */

const STYLE = `
:root {
  --fg: light-dark(#1b1b1b, #d4d4d4); --bg: light-dark(#fff, #1e1e1e); --muted: light-dark(#8a8a8a, #7a7a7a);
  --border: light-dark(#e3e3e3, #333); --at: light-dark(#fff3bf, #4a4220);
  --mono: ui-monospace, "SF Mono", Menlo, "Cascadia Mono", Consolas, monospace;
}
body { margin: 0; color: var(--fg); background: var(--bg); font: 13px/1.45 var(--mono); }
header {
  position: sticky; top: 0; padding: 6px 12px; background: var(--bg);
  border-bottom: 1px solid var(--border); font-family: system-ui, sans-serif;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
img { display: block; max-width: 100%; margin: auto; }
main { counter-reset: line; padding: 4px 0; }
main.message { padding: 12px; font-family: system-ui, sans-serif; }
/* The number beside the text, not in it, so tabs stop where the text starts. */
.line { display: flex; padding-right: 12px; }
.line > span { white-space: pre; tab-size: 4; }
.line::before {
  counter-increment: line; content: counter(line);
  flex: none; width: 5ch; margin-right: 2ch; text-align: right;
  color: var(--muted); -webkit-user-select: none;
}
.line.at { background: var(--at); }
.col { outline: 1px solid currentColor; }
`;

/**
 * Shows the file a file:// link names in win, a blank window: its path, and
 * once it comes, its lines, with the one the link is at, if any; or the picture.
 * @param {Window} win
 * @param {string} uri
 * @param {Promise<File>} file
 */
export async function showFile(win, uri, file) {
    const doc = win.document;
    const {path, line, col} = fileAt(uri);
    doc.title = `${path.split("/").at(-1)}${line ? `:${line}` : ""}`;
    const style = doc.createElement("style");
    style.textContent = STYLE;
    doc.documentElement.style.colorScheme = property("color-scheme"); // as this page is
    const header = doc.createElement("header");
    header.textContent = path;
    const main = doc.createElement("main");
    main.className = "message";
    main.textContent = "Loading…";
    doc.head.append(style);
    doc.body.append(header, main);
    win.addEventListener("keydown", (e) => {
        if (e.key === "Escape") win.close();
    });

    const f = await file;
    if ("error" in f) {
        main.textContent = f.error;
        return;
    }
    if ("picture" in f) {
        const free = () => URL.revokeObjectURL(f.picture);
        if (win.closed) return free();
        win.addEventListener("pagehide", free);
        const image = doc.createElement("img");
        Object.assign(image, {src: f.picture, alt: path});
        return main.replaceChildren(image);
    }
    const lines = f.text.split("\n");
    if (f.text.endsWith("\n")) lines.pop();
    main.className = "";
    main.replaceChildren(...lines.map((text) => {
        const div = doc.createElement("div");
        div.className = "line";
        div.append(doc.createElement("span"));
        /** @type {HTMLElement} */ (div.firstChild).textContent = text;
        return div;
    }));
    const at = line ? main.children[line - 1] : undefined;
    if (!line || !at) return;
    at.classList.add("at");
    const text = lines[line - 1];
    if (col && col <= text.length) {
        const mark = doc.createElement("span");
        mark.className = "col";
        mark.textContent = text[col - 1];
        /** @type {HTMLElement} */ (at.firstChild).replaceChildren(text.slice(0, col - 1), mark, text.slice(col));
    }
    at.scrollIntoView({block: "center"});
}
