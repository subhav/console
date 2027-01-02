/**
 * The files an agent names in what it says, as file:// links: in Markdown's
 * links, in code, and with a line, anywhere.
 */
import {isPath, locationURI} from "../console/recognize.js";

/**
 * Where an agent is.
 * @typedef {{dir: string, home: string, touched: Iterable<string>}} Where touched
 *     are the files it has read or changed, the last last
 */

/** What may follow a path: main.go:12, main.go:12:5, main.go#L12, or lines 12 to 20. */
const LINE = /(?::(\d+)(?::(\d+))?|#L(\d+)(?:C(\d+))?)(?:-L?\d+(?:C\d+)?)?$/;

/**
 * What a link in Markdown goes to, if that's a file.
 * @param {string} href
 * @param {Where} where
 * @returns {string | null}
 */
export function hrefLink(href, where) {
    if (/^file:\/\//.test(href)) {
        const {pathname, hash} = new URL(href);
        return link(decoded(pathname) + hash.replace(/^#(?=\d)/, "#L"), where);
    }
    return /^([a-z][\w+.-]*:(?!\d)|\/\/|#|$)/i.test(href) ? null : link(decoded(href), where);
}

/**
 * The file that a piece of code is the name of, if it is one. Without a line, a
 * folder, or its having been touched, it could be anything: os.Exit.
 * @param {string} code
 * @param {Where} where
 * @returns {string | null}
 */
export function codeLink(code, where) {
    const path = code.replace(LINE, "");
    if (!isPath(path.replace(/^~/, ""))) return null;
    const known = path !== code || /\/.*\.\w+$/.test(path) || Boolean(last(path, where));
    return known ? link(code, where) : null;
}

/** @param {string} text a path, and maybe a line @param {Where} where */
function link(text, where) {
    const [, line, col, l, c] = LINE.exec(text) ?? [];
    const path = text.replace(LINE, "");
    return locationURI(last(path, where) ?? path.replace(/^~(?=\/|$)/, where.home), line ?? l, col ?? c, where);
}

/** The last file touched that a path could be the end of, as its folder may be left out. @param {string} path @param {Where} where */
const last = (path, {touched}) => [...touched].findLast((t) => t === path || t.endsWith(`/${path.replace(/^\.\//, "")}`));

/** @param {string} text */
function decoded(text) {
    try {
        return decodeURIComponent(text);
    } catch {
        return text; // it wasn't encoded
    }
}
