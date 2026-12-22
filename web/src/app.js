/**
 * The app the page is from: what it told the page as it opened it, and what
 * the page asks of it, but for the session itself (connection.js). A client
 * in something else, such as an editor, has its own in place of this,
 * connection.js, window.js and main.js; the rest knows nothing of the app.
 *
 * @typedef {object} Place where a window's shell is, or starts
 * @property {string} [host] as the app names it (see hosts.go)
 * @property {string} [to] what to call it: "" for the app's own machine
 * @property {string} [dir] the directory to start in
 * @property {string} [session] the session to attach to, instead
 *
 * @typedef {{id: string, shell: string, dir?: string, command?: string, attached: boolean, closing?: boolean}} Listed
 *     a session, as console sessions -json lists it
 */

/**
 * Reads the per-launch token, and where the app is if not here. The
 * app prints a URL like http://localhost:14501/#token=..., and we move
 * the token out of the address bar into sessionStorage so it isn't left in
 * history or bookmarks. A page served by something else (console.exe's
 * window serves its own) is told where the app is too: #server=host:port.
 * And #to= names where the app runs sessions, if not on its own machine: a
 * host, or WSL. A window opened from another is also told its place: #host=,
 * and #dir= or #session=. #accent= is the user's accent color, in the app's
 * windows.
 * @returns {{token: string, server: URL, to: string, host: string, dir: string, accent: string}}
 */
function launch() {
    const params = new URLSearchParams(location.hash.slice(1));
    const token = params.get("token");
    if (token) {
        sessionStorage.setItem("token", token);
        for (const name of ["server", "to", "host", "dir", "accent"]) {
            const value = params.get(name);
            if (value) sessionStorage.setItem(name, value);
            else sessionStorage.removeItem(name);
        }
        const session = params.get("session");
        if (session) sessionStorage.setItem("session", session);
        history.replaceState(null, "", location.pathname + location.search);
    }
    const server = sessionStorage.getItem("server");
    return {
        token: sessionStorage.getItem("token") ?? "",
        server: new URL(server ? `http://${server}/` : location.href),
        to: sessionStorage.getItem("to") ?? "",
        host: sessionStorage.getItem("host") ?? "",
        dir: sessionStorage.getItem("dir") ?? "",
        accent: sessionStorage.getItem("accent") ?? "",
    };
}

/** Where the app runs sessions, if not on its own machine: a host, or WSL. */
export function sessionsAt() {
    return launch().to;
}

/** The user's accent color, if the app says it: "" for the console's own. */
export function accentColor() {
    return launch().accent;
}

/**
 * Keeps the accent color for when the page reloads.
 * @param {string} color
 */
export function keepAccent(color) {
    sessionStorage.setItem("accent", color);
}

/**
 * The session the window shows, or "" for a new one: kept for the window,
 * so that a reload attaches to it again.
 */
export function savedSession() {
    return sessionStorage.getItem("session") ?? "";
}

/** @param {string} id */
export function saveSession(id) {
    if (id) sessionStorage.setItem("session", id);
    else sessionStorage.removeItem("session");
}

/**
 * A place, for the app to open a window there: on this window's host,
 * unless it names another.
 * @param {Place} place
 */
export function placeQuery(place) {
    const {host, to} = launch();
    return String(new URLSearchParams({host, to, ...place}));
}

/**
 * This page's URL, for another like it, at place.
 * @param {Place} place
 */
export function pageURL(place) {
    const {token, server} = launch();
    const url = new URL(location.href);
    url.hash = `${new URLSearchParams({token, server: server.host})}&${placeQuery(place)}`;
    return url.href;
}

/**
 * The app's URL for path, with the token, and the host sessions run on.
 * @param {string} path
 */
export function appURL(path) {
    const {token, server, host} = launch();
    const url = new URL(path, server); // with any query of its own
    if (host) url.searchParams.set("host", host);
    url.searchParams.set("token", token);
    return url;
}

/** The WebSocket for the window's session, or a new one. */
export function sessionURL() {
    const url = appURL("/ws");
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    const {dir} = launch();
    const session = savedSession();
    if (session) url.searchParams.set("session", session);
    else if (dir) url.searchParams.set("dir", dir);
    return url;
}

/**
 * The sessions on this window's host, over ssh if need be.
 * @returns {Promise<Listed[]>}
 */
export function listSessions() {
    return get("/sessions");
}

/**
 * The hosts the user can go to.
 * @returns {Promise<{host: string, name: string}[]>}
 */
export function listHosts() {
    return get("/hosts");
}

/** @param {string} path */
async function get(path) {
    const r = await fetch(appURL(path));
    if (!r.ok) throw new Error((await r.text()).trim());
    return r.json();
}

/**
 * Brings the window that shows a session to the front, if the app can.
 * @param {string} id
 * @returns {Promise<boolean>} whether it did
 */
export function raise(id) {
    return fetch(appURL(`/raise?session=${id}`), {method: "POST"}).then((r) => r.json(), () => false);
}
