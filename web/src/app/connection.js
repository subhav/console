/**
 * A page's connection to the console app, speaking JSON.
 *
 * @typedef {import("../console/protocol").Request} Request
 * @typedef {import("../console/protocol").Update} Update
 */
import {connect} from "./app.js";
import {readMessage} from "./message.js";

/** @typedef {import("./app-protocol").Place} Place */

/**
 * A connection to the server, which reconnects when it's lost until it's
 * stopped, as it is once the session has ended (client.js). It retries with
 * backoff, and at once when the window comes back into use.
 */
export class Connection extends EventTarget {
    /** @type {ReturnType<typeof connect> | null} */
    #ws = null;
    /** @type {Request[]} */
    #queue = [];
    #retries = 0;
    #timer = 0;
    /** Whether to reconnect once lost: not once the session has ended, or the page is going. */
    #keep = true;
    /** Whether it's been open: requests sent while it's closed since are dropped. */
    #opened = false;
    #left = new AbortController();

    /** @param {() => Place} place where its session is, or starts */
    constructor(place) {
        super();
        this.place = place;
        const now = () => this.#reconnect(0);
        const {signal} = this.#left;
        addEventListener("online", now, {signal});
        addEventListener("focus", now, {signal});
        document.addEventListener("visibilitychange", () => {
            if (document.visibilityState === "visible") now();
        }, {signal});
        // Going (closed, reloaded, navigated away).
        addEventListener("pagehide", () => (this.#keep = false), {signal});
        // Back from the back/forward cache.
        addEventListener("pageshow", (e) => {
            if (!e.persisted) return;
            this.#keep = true;
            now();
        }, {signal});
    }

    /** Stops reconnecting: the session has ended. */
    stop() {
        this.#keep = false;
        clearTimeout(this.#timer);
    }

    /**
     * Leaves the session on purpose, as a page that closes does: it won't wait
     * long to be attached to again. Once it has heard, the app closes the
     * connection: if this did, what was sent last might be lost, as Wails'
     * streams drop what hasn't gone yet.
     */
    leave() {
        const ws = this.#ws;
        if (ws?.readyState !== WebSocket.OPEN) return this.close();
        ws.send(`{"type":"leave"}`);
        ws.onmessage = null;
        this.stop();
        this.#left.abort();
    }

    /** Closes it for good, saying nothing of the session. */
    close() {
        this.stop();
        this.#left.abort();
        this.#ws?.close();
    }

    /** Says that the user is done with the session. */
    bye() {
        if (this.#ws?.readyState === WebSocket.OPEN) this.#ws.send(`{"type":"bye"}`);
    }

    /** Connects again, as this one seems to be dead: the browser may take minutes to see that. */
    again() {
        const ws = this.#ws;
        if (ws) ws.onopen = ws.onmessage = ws.onclose = null;
        ws?.close();
        this.#ws = null;
        this.dispatchEvent(new Event("close"));
        if (this.#keep) this.connect();
    }

    /** @param {number} delay ms */
    #reconnect(delay) {
        if (!this.#keep || (this.#ws && this.#ws.readyState !== WebSocket.CLOSED)) return;
        clearTimeout(this.#timer);
        this.#timer = setTimeout(() => this.connect(), delay);
    }

    /** What it goes over, each time it connects. @returns {ReturnType<typeof connect>} */
    socket() {
        return connect();
    }

    connect() {
        if (this.#ws && this.#ws.readyState !== WebSocket.CLOSED) return;
        const ws = this.socket();
        this.#ws = ws;
        ws.onopen = () => {
            this.#retries = 0;
            this.#opened = true;
            ws.send(JSON.stringify(this.place()));
            for (const req of this.#queue.splice(0)) ws.send(JSON.stringify(req));
            this.dispatchEvent(new Event("open"));
        };
        ws.onclose = () => {
            this.dispatchEvent(new Event("close"));
            // 0.5s, 1s, 2s, ... up to 15s apart.
            this.#reconnect(Math.min(15000, 500 * 2 ** this.#retries++));
        };
        ws.onmessage = (/** @type {MessageEvent} */ e) => {
            /** @type {Update} */
            const update = readMessage(e);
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
