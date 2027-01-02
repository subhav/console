/**
 * A phone's connection to a session: one that's running, mostly, in a window on
 * the computer or left there, which only looking at it is to leave as it is.
 */
import {Connection} from "../app/connection.js";

/** What uses the shell, as the session has it (Handle, in session.go). */
const USES = new Set(["run", "input", "interrupt", "suspend", "stop", "eof", "dir", "complete", "suggest"]);

/** How long the session has to answer once the phone wakes, in ms. */
const ANSWER = 3000;

export class PhoneConnection extends Connection {
    /**
     * The size and colors it has yet to be told. If the last to use it goes,
     * another client's are the terminal's, if it has said them: so a phone says
     * them only once it uses the shell.
     * @type {Map<string, import("../console/protocol").Request> | null}
     */
    #look = new Map();

    /** @param {() => import("../app/app-protocol").Place} place */
    constructor(place) {
        super(place);
        this.addEventListener("close", () => (this.#look = new Map()));
    }

    /** The app gives a phone's page no token: it has a key of its own (phone.go). */
    socket() {
        return new WebSocket(Object.assign(new URL("/ws", location.href), {protocol: location.protocol === "https:" ? "wss:" : "ws:"}));
    }

    /** @param {import("../console/protocol").Request} req */
    send(req) {
        if (this.#look && (req.type === "resize" || req.type === "colors")) {
            this.#look.set(req.type, req);
            return;
        }
        if (this.#look && USES.has(req.type)) {
            const look = this.#look;
            this.#look = null;
            for (const r of look.values()) super.send(r);
        }
        super.send(req);
    }

    /**
     * Sees that the session is still there, once the phone wakes: the
     * connection may be dead, and the browser not know.
     * @param {import("../console/session.js").Session<any>} session
     */
    async check(session) {
        if (!session.connected || !session.ready) return;
        const late = new Promise((resolve) => setTimeout(resolve, ANSWER, "late"));
        // Looking for nothing is answered at once.
        if (await Promise.race([session.ask("find", {query: ""}), late]) === "late") this.again();
    }
}
