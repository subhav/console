/**
 * The page's connection to its server, which the extension runs for it, and
 * relays messages to and from.
 *
 * @typedef {import("../messages.d.ts").FromPage} FromPage
 * @typedef {import("../messages.d.ts").ToPage} ToPage
 * @typedef {import("../messages.d.ts").Saved} Saved
 */

/** @type {{postMessage(m: FromPage): void, getState(): Saved | undefined, setState(s: Saved): void}} */
const vscode = /** @type {any} */ (globalThis).acquireVsCodeApi();

/** @param {FromPage} m */
export const post = (m) => vscode.postMessage(m);

/** What the page keeps for when it's loaded again. */
export const saved = () => vscode.getState() ?? {};

/** @param {Saved} s */
export const save = (s) => vscode.setState({...saved(), ...s});

/** See client.js's Connection. */
export class Connection extends EventTarget {
    #open = false;
    #keep = true;
    #retries = 0;
    /** @type {import("@console/console/protocol").Request[]} */
    #queue = [];

    constructor() {
        super();
        addEventListener("message", (/** @type {MessageEvent<ToPage>} */ e) => {
            const m = e.data;
            switch (m.type) {
                case "open":
                    this.#open = true;
                    for (const request of this.#queue.splice(0)) post({type: "request", request});
                    this.dispatchEvent(new Event("open"));
                    break;
                case "update":
                    if (m.update.type === "hello") this.#retries = 0;
                    this.dispatchEvent(new CustomEvent("update", {detail: m.update}));
                    break;
                case "closed":
                    this.#open = false;
                    this.dispatchEvent(new Event("close"));
                    // It was lost, or never started: 0.5s, 1s, 2s, ... up to
                    // 15s apart.
                    if (this.#keep) setTimeout(() => this.connect(), Math.min(15000, 500 * 2 ** this.#retries++));
                    break;
            }
        });
    }

    connect() {
        if (this.#keep) post({type: "connect", ...saved()});
    }

    stop() {
        this.#keep = false;
    }

    /** @param {import("@console/console/protocol").Request} request */
    send(request) {
        if (this.#open) post({type: "request", request});
        else this.#queue.push(request);
    }
}
