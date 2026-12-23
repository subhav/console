/**
 * Opening the file a file:// link names: by the server, on the user's
 * desktop; or shown here, where the server's isn't the user's, as over ssh.
 * @param {import("./session.js").Session<any>} session
 * @param {string} uri its fragment may be a line and column: "#12:5"
 * @param {(uri: string, file: Promise<import("./view.js").File>) => void} show
 * @returns {string} what to say of it, if anything
 */
export function openFile(session, uri, show) {
    if (!session.desktop) {
        show(uri, session.read(uri));
        return "";
    }
    session.send({type: "open", uri});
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
