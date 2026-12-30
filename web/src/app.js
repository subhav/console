/**
 * The app the page is from: what it told the page as it opened it, and what
 * the page asks of it, but for the session itself (connection.js). A client
 * in something else, such as an editor, has its own in place of all that's
 * here for the app's pages: it starts from client.js, which, with what that
 * uses, knows nothing of the app.
 *
 * @typedef {object} Place where a console's shell is, or starts
 * @property {string} [host] as the app names it (see hosts.go): "" for where
 *     it runs sessions itself
 * @property {string} [to] what to call it, if it has a name: the same always,
 *     for one host (see sameHost)
 * @property {string} [dir] the directory to start in
 * @property {string} [shell] the shell to start, if not the usual: as the host lists it
 * @property {string} [session] the session to attach to, instead; or ALL
 * @property {string} [agent] instead of a shell, the conversation with an agent to show, by its id; or NEW:
 *     which is in session, if that's there still
 *
 * @typedef {{id: string, shell: string, dir?: string, command?: string, attached: boolean, closing?: boolean, started?: number, since?: number,
 *     activity?: Omit<import("./protocol").Activity, "type">, last?: import("./protocol").Command, agent?: string}} Listed
 *     a session, as console sessions -json lists it; agent is the conversation, or NEW, of one that's an agent's; since is when its last client went,
 *     and last the last command, running or not
 *
 * @typedef {{revision?: string, time?: string, modified?: boolean}} Build the
 *     commit the app was built from, and when that was, if it was built from one
 */

import {WailsSocket} from "@vendor/wails";

/** In a Place, for every session there that's detached, each in a tab (see Page.attachAll). */
export const ALL = "all";
/** In a Place, for a conversation that's yet to begin. */
export const NEW = "new";

/**
 * Reads what the app launched the page with, the per-launch token first. The
 * app prints a URL like http://localhost:14501/#token=..., and we move
 * all of it out of the address bar into sessionStorage, so the token isn't
 * left in history or bookmarks. A window of the app's own is served in the app's
 * process, and has an empty one.
 * #local= is what the app calls its own machine, if it has a name for it ("WSL").
 * #host=, #to=, #dir=, #shell=, #session= and #agent= are the first console's Place. #accent= is
 * the user's accent color, in the app's windows, and #material= what the
 * system draws behind the page where it's transparent ("mica"), or has its
 * toolbars' buttons made of ("glass"). #text= is the
 * size of the consoles' text, in px, if the user has changed it. #gtk=3 is for
 * a Linux desktop whose apps look as GTK 3's (platform/gtk3.css), and #contrast
 * for a user of another who needs more. #vscode is for a computer that has VS Code. #app is for
 * the app's window, in one of a browser's that the app opened ("window"); or
 * to work on it, in a browser's tab (#app=tab, by console web -app).
 */
function launch() {
    const params = new URLSearchParams(location.hash.slice(1));
    if (!params.has("token")) return;
    for (const name of ["token", "local", "accent", "material", "gtk", "text"]) sessionStorage.setItem(name, params.get(name) ?? "");
    for (const name of ["contrast", "vscode"]) sessionStorage.setItem(name, params.has(name) ? "1" : "");
    sessionStorage.setItem("app", params.has("app") ? params.get("app") || "window" : "");
    /** @type {Place} */
    const place = {};
    for (const name of /** @type {const} */ (["host", "to", "dir", "shell", "session", "agent"])) {
        const value = params.get(name);
        if (value) place[name] = value;
    }
    savePlaces([place], {halves: [0], fronts: [0]});
    history.replaceState(null, "", location.pathname + location.search);
}

/** What the page was launched with, or has kept since; "" for nothing. @param {string} name */
function launched(name) {
    launch();
    return sessionStorage.getItem(name) ?? "";
}

/** The user's accent color, if the app says it: "" for the console's own. */
export function accentColor() {
    return launched("accent");
}

/** What the system's windows are made of, if not a plain color: "mica", "glass" or "". */
export function material() {
    return launched("material");
}

/** Whether the desktop's apps look as GTK 3's, not as libadwaita's. */
export function gtk3() {
    return launched("gtk") === "3";
}

/** Whether the user needed more contrast as the app started: a browser on Linux doesn't say. */
export function highContrast() {
    return Boolean(launched("contrast"));
}

/** Whether the user's computer has VS Code, to open a file in. */
export function hasVSCode() {
    return Boolean(launched("vscode"));
}

/** Whether to show the app's window, and in what: "window", "tab", or "" for not. */
export function inApp() {
    return launched("app");
}

/**
 * Keeps the accent color for when the page reloads.
 * @param {string} color
 */
export function keepAccent(color) {
    sessionStorage.setItem("accent", color);
}

/** The size of the text, in px, if the user has changed it, or 0. */
export function textSize() {
    return Number(launched("text"));
}

/**
 * Keeps it for when the page reloads.
 * @param {number} size
 */
export function keepTextSize(size) {
    sessionStorage.setItem("text", String(size || ""));
}

/** What savePlaces kept. @returns {{places: Place[], halves: number[], fronts: number[]}} */
export function savedPlaces() {
    const places = JSON.parse(launched("places") || "[{}]");
    return {places, ...JSON.parse(launched("shown") || `{"halves": [0], "fronts": [0]}`)};
}

/**
 * @param {Place[]} places
 * @param {{halves: number[], fronts: number[]}} shown which half of the window
 *     each is in, and which are in front, the last the one with the focus
 */
export function savePlaces(places, shown) {
    sessionStorage.setItem("places", JSON.stringify(places));
    sessionStorage.setItem("shown", JSON.stringify(shown));
}

/**
 * Another place on the same host as one.
 * @param {Place} place
 * @param {{dir?: string, shell?: string, session?: string, agent?: string}} at
 * @returns {Place}
 */
export function beside({host, to}, at) {
    return {host, to, ...at};
}

/** @param {Place} a @param {Place} b */
export function sameHost(a, b) {
    return (a.to ?? "") === (b.to ?? "");
}

/**
 * The app's own machine; on Windows, its WSL.
 * @returns {Place}
 */
export function localPlace() {
    return {host: ".", to: launched("local")};
}

/**
 * A place, for the app to open a window there.
 * @param {Place} place
 */
export function placeQuery({host = "", to = "", dir, shell, session, agent}) {
    return String(new URLSearchParams({host, to, ...(dir ? {dir} : {}), ...(shell ? {shell} : {}), ...(session ? {session} : {}), ...(agent ? {agent} : {})}));
}

/**
 * The place placeQuery made this of.
 * @param {string} query
 * @returns {Place}
 */
export function placeOf(query) {
    return Object.fromEntries(new URLSearchParams(query));
}

/**
 * This page's URL, for another like it, at place.
 * @param {Place} place
 */
export function pageURL(place) {
    const app = inApp();
    const url = new URL(location.href);
    url.hash = `${new URLSearchParams({token: launched("token"), local: launched("local"), ...(app ? {app} : {})})}&${placeQuery(place)}`;
    return url.href;
}

/**
 * The app's URL for path, with the token if there is one, and a host it's about.
 * @param {string} path
 * @param {string} [host]
 */
export function appURL(path, host) {
    const url = new URL(path, location.href); // with any query of its own
    if (host) url.searchParams.set("host", host);
    if (launched("token")) url.searchParams.set("token", launched("token"));
    return url;
}

/**
 * A connection to the app, for a session: it's to say first at what Place. A
 * window of the app's own, with no token, has it in-process.
 * @returns {WebSocket | WailsSocket}
 */
export function connect() {
    if (!launched("token")) return new WailsSocket("session");
    const url = appURL("/ws");
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    return new WebSocket(url);
}

/**
/**
 * The sessions on a host, over ssh if need be; the shells it has, and which of
 * them is the usual; and the user's home folder there.
 * @param {string} [host]
 * @returns {Promise<{sessions: Listed[], shells: string[], shell: string, home?: string}>}
 */
export function listSessions(host) {
    return get("/sessions", host);
}

/**
 * The sessions on a host, now and each time they change, till it's lost.
 * @param {string | undefined} host
 * @param {(sessions: Listed[]) => void} on
 * @returns {ReturnType<typeof connect>} which it's over
 */
export function watchSessions(host, on) {
    const ws = connect();
    ws.onopen = () => ws.send(JSON.stringify({host, watch: true}));
    ws.onmessage = (/** @type {MessageEvent} */ e) => {
        const told = JSON.parse(typeof e.data === "string" ? e.data : new TextDecoder().decode(e.data));
        if (told.sessions) on(told.sessions);
        else ws.close(); // an older console there can't say
    };
    return ws;
}

/** The monospace fonts on this computer. @returns {Promise<string[]>} */
export function listFonts() {
    return get("/fonts");
}

/**
 * The hosts the user can go to from one.
 * @param {string} [host]
 * @returns {Promise<{host: string, name: string}[]>}
 */
export function listHosts(host) {
    return get("/hosts", host);
}

/**
 * A port of a host's that's this computer's too: there, and here.
 * @typedef {{there: number, here: number, new?: boolean}} Port
 */

/**
 * The ports forwarded from a host.
 * @param {string} [host]
 * @returns {Promise<Port[]>}
 */
export function listPorts(host) {
    return get("/ports", host);
}

/**
 * Forwards one, if it isn't yet.
 * @param {string | undefined} host
 * @param {number} port
 * @returns {Promise<Port>}
 */
export async function forwardPort(host, port) {
    return (await post("/forward", host, String(port))).json();
}

/** @param {string | undefined} host @param {number} port */
export async function stopForwarding(host, port) {
    await post("/forward?stop", host, String(port));
}

/**
 * Which build the app is.
 * @returns {Promise<Build>}
 */
export function buildInfo() {
    return get("/build");
}

/**
 * What's in the file on a host that a file:// link names, or why it can't be shown.
 * @param {string | undefined} host
 * @param {string} uri
 * @returns {Promise<import("./file-tab.js").File>}
 */
export async function readFile(host, uri) {
    try {
        const r = await fetch(appURL(`/file?${new URLSearchParams({uri})}`, host));
        if (!r.ok) return {error: (await r.text()).trim()};
        const picture = r.headers.get("Content-Type")?.startsWith("image/");
        return picture ? {picture: URL.createObjectURL(await r.blob())} : {text: await r.text()};
    } catch (e) {
        return {error: e instanceof Error ? e.message : String(e)};
    }
}

/**
 * Opens one with the host's default application, or in the user's editor there.
 * @param {string | undefined} host
 * @param {{uri: string, editor?: boolean, program?: boolean}} link program is
 *     set once the user has said to open it, though it's one
 * @returns {Promise<string>} what program it is, if it wasn't opened as it's one
 */
export async function openFile(host, link) {
    return (await (await post("/file", host, JSON.stringify(link))).json()).program ?? "";
}

/** @param {string} path @param {string} [host] */
async function get(path, host) {
    const r = await fetch(appURL(path, host));
    if (!r.ok) throw new Error((await r.text()).trim());
    return r.json();
}

/**
 * The sessions the app's windows show, that raise can bring to the front.
 * @returns {Promise<string[]>}
 */
export function shownSessions() {
    return get("/shown");
}

/**
 * Brings the window that shows a session to the front, if the app can.
 * @param {string} id
 * @returns {Promise<boolean>} whether it did
 */
export function raise(id) {
    return fetch(appURL(`/raise?session=${id}`), {method: "POST"}).then((r) => r.json(), () => false);
}

/**
 * Opens a file on another host in VS Code, on the user's computer.
 * @param {string | undefined} host
 * @param {string} file as path:line:column
 */
export async function openInVSCode(host, file) {
    await post("/vscode", host, file);
}

/**
 * A phone that's paired.
 * @typedef {{id: string, name: string, paired: number}} Phone
 */

/** @returns {Promise<Phone[]>} */
export function listPhones() {
    return get("/phones");
}

/**
 * A code to pair a phone with, once, in a link: as a QR code too, a string of
 * 0s and 1s for each row, unless it's too long. It's good until a time.
 * @returns {Promise<{link: string, until: number, qr: string[] | null}>}
 */
export async function pairingCode() {
    return (await post("/pair", undefined, "")).json();
}

/** Has a phone no longer be paired. @param {string} id */
export async function unpair(id) {
    await post("/unpair", undefined, id);
}

/** @param {string} path @param {string | undefined} host @param {string} body */
async function post(path, host, body) {
    const r = await fetch(appURL(path, host), {method: "POST", body});
    if (!r.ok) throw new Error((await r.text()).trim());
    return r;
}
