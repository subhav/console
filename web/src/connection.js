/**
 * WebSocket connection to the console server, speaking JSON.
 *
 * @typedef {import("./protocol").Request} Request
 * @typedef {import("./protocol").Update} Update
 */

/**
 * Reads the per-launch token. The server prints a URL like
 * http://localhost:14501/#token=..., and we move the token out of the
 * address bar into sessionStorage so it isn't left in history or bookmarks.
 * @returns {string}
 */
function takeToken() {
    const fromHash = new URLSearchParams(location.hash.slice(1)).get("token");
    if (fromHash) {
        sessionStorage.setItem("token", fromHash);
        history.replaceState(null, "", location.pathname + location.search);
    }
    return sessionStorage.getItem("token") ?? "";
}

export class Connection extends EventTarget {
    /** @type {WebSocket | null} */
    #ws = null;
    /** @type {Request[]} */
    #queue = [];

    connect() {
        const url = new URL("/ws", location.href);
        url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
        url.searchParams.set("token", takeToken());

        const ws = new WebSocket(url);
        this.#ws = ws;
        ws.onopen = () => {
            for (const req of this.#queue.splice(0)) ws.send(JSON.stringify(req));
            this.dispatchEvent(new Event("open"));
        };
        ws.onclose = () => this.dispatchEvent(new Event("close"));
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
