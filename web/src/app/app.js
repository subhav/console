/**
 * The app the page is from: what the page asks of it, but for the session itself
 * (connection.js). What it's told is in launch.js and window.js. A client
 * in something else, such as an editor, has its own in place of all that's
 * here for the app's pages: it starts from client.js, which, with what that
 * uses, knows nothing of the app.
 *
 * @typedef {import("./app-protocol").Place} Place
 * @typedef {import("./app-protocol").Listed} Listed
 * @typedef {import("./app-protocol").Port} Port
 */

import {WailsSocket} from "@vendor/wails";
import {launchQuery, launched} from "./launch.js";

/** In a Place, for every session there that's detached, each in a tab (see Page.attachAll). */
export const ALL = "all";
/** In a Place, for a conversation that's yet to begin. */
export const NEW = "new";

/**
 * Another place on the same host as one.
 * @param {Place} place
 * @param {{dir?: string, shell?: string, session?: string, agent?: string, find?: string}} at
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
 * The app's own machine; on Windows, that or a WSL distribution, by the settings.
 * @returns {Place}
 */
export function localPlace() {
    return {host: ".", to: launched().local};
}

/** Whether a place is on a host that the app goes to over ssh, and not on this computer, as WSL is. @param {Place} place */
export function isRemote({host, to}) {
    if (host) return host !== "." && !host.includes(":"); // see hosts.go
    return !sameHost({to}, localPlace());
}

/**
 * This page's URL, for another like it, at place.
 * @param {Place} place
 */
export function pageURL(place) {
    const url = new URL(location.href);
    url.hash = launchQuery({...launched(), place});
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
    const {token} = launched();
    if (token) url.searchParams.set("token", token);
    return url;
}

/**
 * A connection to the app, for a session: it's to say first at what Place. A
 * window of the app's own, with no token, has it in-process.
 * @returns {WebSocket | WailsSocket}
 */
export function connect() {
    if (!launched().token) return new WailsSocket("session");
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
 * The hosts the user can go to.
 * @returns {Promise<import("./app-protocol").KnownHost[]>}
 */
export function listHosts() {
    return get("/hosts");
}

/**
 * The folders the user has run commands in, on any host, the last first.
 * @returns {Promise<import("./app-protocol").UsedFolder[]>}
 */
export function listFolders() {
    return get("/folders");
}

/** Has one be the last. @param {import("./app-protocol").UsedFolder} folder */
export async function useFolder(folder) {
    await post("/folders", undefined, JSON.stringify(folder));
}

/** Takes one out, as it's gone. @param {import("./app-protocol").UsedFolder} folder */
export async function forgetFolder(folder) {
    await post("/folders?forget", undefined, JSON.stringify(folder));
}

/** @typedef {import("./app-protocol").KeptConversation} KeptConversation */

/** The conversations with agents there are, on any host, as far as the app was told. @returns {Promise<KeptConversation[]>} */
export function listConversations() {
    return get("/conversations");
}

/**
 * Those that a host finds in a folder, or if that's "", in any, in the files its agent keeps: all, or
 * those with what's looked for. It fails if where that keeps them isn't known.
 * @param {string | undefined} host
 * @param {string} dir
 * @param {string} [look]
 * @param {AbortSignal} [signal]
 * @returns {Promise<import("./app-protocol").FoundConversation[]>}
 */
export async function findConversations(host, dir, look = "", signal) {
    const url = appURL("/conversations/find", host);
    url.searchParams.set("dir", dir);
    url.searchParams.set("look", look);
    const r = await fetch(url, {signal});
    if (!r.ok) throw new Error(await r.text());
    return (await r.json()).conversations;
}

/**
 * The folders on a host that a path being typed may go on to, for what has no
 * shell there to ask: none, if that can't be known now.
 * @param {string | undefined} host
 * @param {string} dir where it's from
 * @param {string} path
 * @returns {Promise<string[]>}
 */
export async function findFolders(host, dir, path) {
    const url = appURL("/folders/find", host);
    url.searchParams.set("dir", dir);
    url.searchParams.set("path", path);
    const r = await fetch(url).catch(() => null);
    return r?.ok ? (await r.json()).folders : [];
}

/** Tells it of a host's, as the agent there lists them: of a folder's, or of all. @param {{host: string, dir?: string, conversations: Omit<KeptConversation, "host">[]}} listed */
export async function keepConversations(listed) {
    await post("/conversations", undefined, JSON.stringify(listed));
}

/** Has one be listed no more, till it's gone on with. The agent still has it. @param {{host: string, id: string}} one */
export async function removeConversation(one) {
    await post("/conversations/remove", undefined, JSON.stringify(one));
}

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
 * @returns {Promise<import("./app-protocol").Build>}
 */
export function buildInfo() {
    return get("/build");
}

/**
 * What's in the file on a host that a file:// link names, or why it can't be shown.
 * @param {string | undefined} host
 * @param {string} uri
 * @returns {Promise<import("../console/file-tab.js").File>}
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

/** @returns {Promise<import("./app-protocol").Phone[]>} */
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
