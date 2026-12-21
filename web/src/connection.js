/**
 * WebSocket connection to the console app, speaking JSON.
 *
 * @typedef {import("./protocol").Request} Request
 * @typedef {import("./protocol").Update} Update
 *
 * @typedef {object} Place where a window's shell is, or starts
 * @property {string} [host] as the app names it (see hosts.go)
 * @property {string} [to] what to call it: "" for the app's own machine
 * @property {string} [dir] the directory to start in
 * @property {string} [session] the session to attach to, instead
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
export function serverURL(path) {
    const {token, server, host} = launch();
    const url = new URL(path, server); // with any query of its own
    if (host) url.searchParams.set("host", host);
    url.searchParams.set("token", token);
    return url;
}

/**
 * A connection to the server, which reconnects when it's lost until it's
 * stopped, as it is once the session has ended (main.js): to the session it
 * names, if any, or else to a new one. It retries with backoff, and at once
 * when the window comes back into use.
 */
export class Connection extends EventTarget {
    /** @type {WebSocket | null} */
    #ws = null;
    /** @type {Request[]} */
    #queue = [];
    #retries = 0;
    #timer = 0;
    /** Whether to reconnect once lost: not once the session has ended, or the page is going. */
    #keep = true;
    /** Whether it's been open: requests sent while it's closed since are dropped. */
    #opened = false;

    constructor() {
        super();
        const now = () => this.#reconnect(0);
        addEventListener("online", now);
        addEventListener("focus", now);
        document.addEventListener("visibilitychange", () => {
            if (document.visibilityState === "visible") now();
        });
        // Going (closed, reloaded, navigated away).
        addEventListener("pagehide", () => (this.#keep = false));
        // Back from the back/forward cache.
        addEventListener("pageshow", (e) => {
            if (!e.persisted) return;
            this.#keep = true;
            now();
        });
    }

    /**
     * The session to attach to, as it connects, or "" for a new one: kept
     * for the window, so that a reload attaches to it again.
     */
    get session() {
        return sessionStorage.getItem("session") ?? "";
    }

    set session(id) {
        if (id) sessionStorage.setItem("session", id);
        else sessionStorage.removeItem("session");
    }

    /** Stops reconnecting: the session has ended. */
    stop() {
        this.#keep = false;
        clearTimeout(this.#timer);
    }

    /** @param {number} delay ms */
    #reconnect(delay) {
        if (!this.#keep || (this.#ws && this.#ws.readyState !== WebSocket.CLOSED)) return;
        clearTimeout(this.#timer);
        this.#timer = setTimeout(() => this.connect(), delay);
    }

    connect() {
        if (this.#ws && this.#ws.readyState !== WebSocket.CLOSED) return;
        const url = serverURL("/ws");
        url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
        const {dir} = launch();
        if (this.session) url.searchParams.set("session", this.session);
        else if (dir) url.searchParams.set("dir", dir);

        const ws = new WebSocket(url);
        this.#ws = ws;
        ws.onopen = () => {
            this.#retries = 0;
            this.#opened = true;
            for (const req of this.#queue.splice(0)) ws.send(JSON.stringify(req));
            this.dispatchEvent(new Event("open"));
        };
        ws.onclose = () => {
            this.dispatchEvent(new Event("close"));
            // 0.5s, 1s, 2s, ... up to 15s apart.
            this.#reconnect(Math.min(15000, 500 * 2 ** this.#retries++));
        };
        ws.onmessage = (e) => {
            /** @type {Update} */
            const update = JSON.parse(e.data);
            this.dispatchEvent(new CustomEvent("update", {detail: update}));
        };
    }

    /** @param {Request} req */
    send(req) {
        if (this.#ws?.readyState === WebSocket.OPEN) {
            this.#ws.send(JSON.stringify(req));
        } else if (!this.#opened) {
            // Sent once there's a shell; but not to a session attached to
            // again, which may have moved on.
            this.#queue.push(req);
        }
    }
}
