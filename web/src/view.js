/**
 * A file a link in output names, shown in a window of its own where the
 * server can't open it on the user's desktop (see ConsoleElement.show): a
 * stopgap, until files show in the console's own panels.
 *
 * The console draws it into a blank window it opened, which loads nothing:
 * the app's own window (WebView2) serves pages only to itself, not to the
 * windows it opens.
 */

/** @typedef {{text: string} | {error: string}} File the text, or why there's none */

const STYLE = `
:root {
  color-scheme: light dark;
  --fg: #1b1b1b; --bg: #fff; --muted: #8a8a8a; --border: #e3e3e3; --at: #fff3bf;
  --mono: ui-monospace, "SF Mono", Menlo, Consolas, monospace;
}
@media (prefers-color-scheme: dark) {
  :root { --fg: #d4d4d4; --bg: #1e1e1e; --muted: #7a7a7a; --border: #333; --at: #4a4220; }
}
body { margin: 0; color: var(--fg); background: var(--bg); font: 13px/1.45 var(--mono); }
header {
  position: sticky; top: 0; padding: 6px 12px; background: var(--bg);
  border-bottom: 1px solid var(--border); font-family: system-ui, sans-serif;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
main { counter-reset: line; padding: 4px 0; }
main.message { padding: 12px; font-family: system-ui, sans-serif; }
/* The number beside the text, not in it, so tabs stop where the text starts. */
.line { display: flex; padding-right: 12px; }
.line > span { white-space: pre; tab-size: 4; }
.line::before {
  counter-increment: line; content: counter(line);
  flex: none; width: 5ch; margin-right: 2ch; text-align: right;
  color: var(--muted); user-select: none;
}
.line.at { background: var(--at); }
.col { outline: 1px solid currentColor; }
`;

/**
 * Shows the file a file:// link names in win, a blank window: its path, and
 * once it comes, its lines, with the one the link is at, if any.
 * @param {Window} win
 * @param {string} uri
 * @param {Promise<File>} file
 */
export async function showFile(win, uri, file) {
    const doc = win.document;
    const url = new URL(uri);
    const path = decodeURIComponent(url.pathname);
    const [line, col] = url.hash.slice(1).split(":").map(Number);
    doc.title = `${path.split("/").at(-1)}${line ? `:${line}` : ""}`;
    const style = doc.createElement("style");
    style.textContent = STYLE;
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
    if (!at) return;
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
