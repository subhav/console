/**
 * Opening the file a file:// link names: by its host, on the user's desktop; or
 * shown here, where the host's isn't the user's, as over ssh.
 *
 * @typedef {"app" | "editor" | "panel"} Opener what a file opens in: its
 *     default application, the user's editor, or the console
 */

/**
 * What a click opens a file in: the editor, if the link has a line, to go to
 * that; and here, where there's no desktop. A script that would run opens to
 * be read: in the editor, or if there's none, here. Or what the user has set, if
 * it can be that.
 * @param {{desktop: boolean, editor: string, scripts: string[]}} host what it has: see Host (protocol.d.ts)
 * @param {string} uri its fragment may be a line and column: "#12:5"
 * @param {Opener | ""} [set]
 * @returns {Opener}
 */
export function clickOpens({desktop, editor, scripts}, uri, set = "") {
    if (set === "panel" || set === "editor" && editor) return set;
    if (!desktop) return "panel";
    const {path, line} = fileAt(uri);
    // Windows doesn't see dots and spaces at the end.
    const script = scripts.some((ext) => path.toLowerCase().replace(/[. ]+$/, "").endsWith(ext));
    if (editor && (line && set !== "app" || script)) return "editor";
    return script ? "panel" : "app";
}

/**
 * A place in a file, as editors have it: "main.go:12:5".
 * @param {{path: string, line?: number, col?: number}} at
 */
export function positioned({path, line, col}) {
    return [path, line, col].filter(Boolean).join(":");
}

/**
 * The file a file:// link names, and where in it.
 * @param {string} uri
 * @returns {{path: string, line?: number, col?: number}}
 */
export function fileAt(uri) {
    const {pathname, hash} = new URL(uri);
    const [line, col] = hash.slice(1).split(":").map(Number);
    return {path: decodeURIComponent(pathname), line: line || undefined, col: col || undefined};
}
