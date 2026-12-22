/**
 * WebSocket connection to the console app, speaking JSON.
 *
 * @typedef {import("./protocol").Request} Request
 * @typedef {import("./protocol").Update} Update
 */
import {sessionURL} from "./app.js";

/**
 * A connection to the server, which reconnects when it's lost until it's
 * stopped, as it is once the session has ended (main.js). It retries with backoff, and at once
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
        const ws = new WebSocket(sessionURL());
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
