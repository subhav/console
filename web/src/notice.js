/**
 * A note in the status bar, like "Copied": feedback for an action with
 * nothing else to show for it. It goes after a moment.
 */

/** How long a note shows. */
const NOTICE_MS = 2000;

export class Notice {
    /** @param {import("lit").ReactiveControllerHost} host */
    constructor(host) {
        this.host = host;
        this.text = "";
        this.timer = 0;
        host.addController(this);
    }

    /** @param {string} text */
    show(text) {
        this.text = text;
        clearTimeout(this.timer);
        this.timer = setTimeout(() => {
            this.text = "";
            this.host.requestUpdate();
        }, NOTICE_MS);
        this.host.requestUpdate();
    }

    hostDisconnected() {
        clearTimeout(this.timer);
    }
}
