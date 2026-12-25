/**
 * Opening the file a file:// link names: by the server, on the user's
 * desktop; or shown here, where the server's isn't the user's, as over ssh.
 *
 * @typedef {"app" | "editor" | "panel"} Opener what a file opens in: its
 *     default application, the user's editor, or the console
 */

/**
 * What a click opens a file in: the editor, if the link has a line, to go to
 * that; and here, where there's no desktop. A script that would run opens to
 * be read: in the editor, or if there's none, here.
 * @param {import("./session.js").Session<any>} session
 * @param {string} uri its fragment may be a line and column: "#12:5"
 * @returns {Opener}
 */
export function clickOpens({desktop, editor, scripts}, uri) {
    if (!desktop) return "panel";
    const {path, line} = fileAt(uri);
    // Windows doesn't see dots and spaces at the end.
    const script = scripts.some((ext) => path.toLowerCase().replace(/[. ]+$/, "").endsWith(ext));
    if (editor && (line || script)) return "editor";
    return script ? "panel" : "app";
}

/**
 * @param {import("./session.js").Session<any>} session
 * @param {string} uri
 * @param {Opener} opener
 * @param {(uri: string, file: Promise<import("./file-tab.js").File>) => void} show
 * @returns {string} what to say of it, if anything
 */
export function openFile(session, uri, opener, show) {
    if (opener === "panel") {
        show(uri, session.read(uri));
        return "";
    }
    session.send({type: "open", uri, ...opener === "editor" ? {editor: true} : {}});
    const {path, line, col} = fileAt(uri);
    return `Opening ${positioned({path: path.split("/").filter(Boolean).at(-1) ?? path, line, col})}…`;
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
