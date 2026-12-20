/**
 * A file a link in output names, shown in a window of its own (view.html),
 * where the server can't open it on the user's desktop (see
 * ConsoleElement.show): a stopgap, until files show in the console's own
 * panels. The console that opened the window sends the file when asked.
 */

/** @typedef {{uri: string} & ({text: string} | {error: string})} Shown */

const header = /** @type {HTMLElement} */ (document.querySelector("header"));
const main = /** @type {HTMLElement} */ (document.querySelector("main"));

addEventListener("message", (e) => {
    if (e.origin === location.origin && e.source === opener) show(/** @type {Shown} */ (e.data));
});
if (opener) opener.postMessage("file?", location.origin);
else main.textContent = "Nothing to show.";
addEventListener("keydown", (e) => {
    if (e.key === "Escape") close();
});

/**
 * Shows file: its path, and its lines, with the one it's at, if any.
 * @param {Shown} file
 */
export function show(file) {
    const url = new URL(file.uri);
    const path = decodeURIComponent(url.pathname);
    const [line, col] = url.hash.slice(1).split(":").map(Number);
    header.textContent = path;
    document.title = `${path.split("/").at(-1)}${line ? `:${line}` : ""}`;
    if ("error" in file) {
        main.textContent = file.error;
        return;
    }
    const lines = file.text.split("\n");
    if (file.text.endsWith("\n")) lines.pop();
    main.className = "";
    main.replaceChildren(...lines.map((text) => {
        const div = document.createElement("div");
        div.className = "line";
        div.append(document.createElement("span"));
        /** @type {HTMLElement} */ (div.firstChild).textContent = text;
        return div;
    }));
    const at = line ? main.children[line - 1] : undefined;
    if (!at) return;
    at.classList.add("at");
    const text = lines[line - 1];
    if (col && col <= text.length) {
        const mark = document.createElement("span");
        mark.className = "col";
        mark.textContent = text[col - 1];
        /** @type {HTMLElement} */ (at.firstChild).replaceChildren(text.slice(0, col - 1), mark, text.slice(col));
    }
    at.scrollIntoView({block: "center"});
}
