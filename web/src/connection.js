/**
 * WebSocket connection to the console server, speaking JSON.
 *
 * @typedef {import("./protocol").Request} Request
 * @typedef {import("./protocol").Update} Update
 */

/**
 * Reads the per-launch token, and where the server is if not here. The
 * server prints a URL like http://localhost:14501/#token=..., and we move
 * the token out of the address bar into sessionStorage so it isn't left in
 * history or bookmarks. A page served by something else (console.exe's
 * window serves its own) is told where the server is too: #server=host:port.
 * @returns {{token: string, server: URL}}
 */
function launch() {
    const params = new URLSearchParams(location.hash.slice(1));
    const token = params.get("token");
    if (token) {
        sessionStorage.setItem("token", token);
        const server = params.get("server");
        if (server) sessionStorage.setItem("server", server);
        else sessionStorage.removeItem("server");
        history.replaceState(null, "", location.pathname + location.search);
    }
    const server = sessionStorage.getItem("server");
    return {
        token: sessionStorage.getItem("token") ?? "",
        server: new URL(server ? `http://${server}/` : location.href),
    };
}

/**
 * The server's URL for path, with the token.
 * @param {string} path
 */
function serverURL(path) {
    const {token, server} = launch();
    const url = new URL(path, server);
    url.searchParams.set("token", token);
    return url;
}

/**
 * A connection to the server, which reconnects (to a new shell) when it's
 * lost without the shell exiting: after the computer sleeps, say. It retries
 * with backoff, and at once when the window comes back into use.
 */
export class Connection extends EventTarget {
    /** @type {WebSocket | null} */
    #ws = null;
    /** @type {Request[]} */
    #queue = [];
    #retries = 0;
    #timer = 0;
    /** Whether to reconnect once lost: not once the shell exited, or the page is going. */
    #keep = true;

    constructor() {
        super();
        const now = () => this.#reconnect(0);
        addEventListener("online", now);
        addEventListener("focus", now);
        document.addEventListener("visibilitychange", () => {
            if (document.visibilityState === "visible") now();
        });
        // Going (closed, reloaded, navigated away): tell the server, so in
        // app mode it doesn't wait for this window to come back. A beacon is
        // what browsers reliably send as a page goes.
        addEventListener("pagehide", () => {
            this.#keep = false;
            navigator.sendBeacon(serverURL("/bye"));
        });
        // Back from the back/forward cache.
        addEventListener("pageshow", (e) => {
            if (!e.persisted) return;
            this.#keep = true;
            now();
        });
    }

    /** Stops reconnecting: the shell exited. */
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

        const ws = new WebSocket(url);
        this.#ws = ws;
        ws.onopen = () => {
            this.#retries = 0;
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
        } else {
            this.#queue.push(req);
        }
    }
}
