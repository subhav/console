/**
 * The screen of a program that uses the full screen (as vim, top and htop
 * do), drawn in its command's output by xterm.js,
 * which is loaded the first time one is needed.
 *
 * It draws, and answers for the terminal: its replies to the program's
 * queries, and the mouse, while the program asks for it, go to onData.
 * Keys don't: they go to the program from the raw input, as they do to any
 * program reading keys (console.js), so the app's keys work the same. Its
 * size is the scroller's to set (scroller.js): the terminal's, which is that
 * of the view, below the command's input, in the window last used.
 */

import {fontSize, lineHeight, offAppearance, onAppearance, property} from "./appearance.js";

export class Screen {
    constructor() {
        this.el = document.createElement("div");
        this.el.className = "screen";
        /** @type {import("@vendor/xterm").Terminal | null} */
        this.term = null;
        /** @type {((term: import("@vendor/xterm").Terminal) => void)[]} what's to be done once xterm.js loads */
        this.pending = [];
        this.cols = 80;
        this.rows = 24;
        this.disposed = false;
        /** @type {(data: string) => void} what the terminal sends the program */
        this.onData = () => {};
        this.write("\x1b[?1049h");
        /** Settles once it draws, or would have but for being disposed. */
        this.ready = import("@vendor/xterm").then(({Terminal}) => {
            if (this.disposed) return;
            const term = new Terminal({
                fontFamily: property("--mono"),
                fontSize: fontSize(),
                scrollback: 0,
                // The raw input keeps the focus, so the cursor always looks
                // as when the terminal isn't focused.
                cursorInactiveStyle: "block",
                theme: theme(),
            });
            term.attachCustomKeyEventHandler(() => false);
            // The wheel scrolls the view, unless the program takes the mouse.
            term.attachCustomWheelEventHandler(() => term.modes.mouseTrackingMode !== "none");
            term.onData((data) => this.onData(data));
            term.open(this.el);
            this.term = term;
            for (const f of this.pending.splice(0)) f(term);
            onAppearance(this.restyle);
        });
    }

    /** @param {(term: import("@vendor/xterm").Terminal) => void} f */
    do(f) {
        if (this.term) f(this.term);
        else this.pending.push(f);
    }

    /** @param {string} data */
    write(data) {
        this.do((term) => term.write(data));
    }

    /**
     * How many rows fit in a height, in px.
     * @param {number} height
     */
    rowsFor(height) {
        const drawn = this.term?.element?.querySelector(".xterm-screen");
        const line = drawn instanceof HTMLElement && drawn.offsetHeight ? drawn.offsetHeight / (this.term?.rows ?? 1) : lineHeight();
        return Math.max(5, Math.floor(height / line));
    }

    /**
     * Its size from here on in what's written: programs count on when it
     * changed, and xterm.js takes a while to get to what it's given.
     * @param {number} cols
     * @param {number} rows
     */
    resize(cols, rows) {
        if (cols === this.cols && rows === this.rows) return;
        this.cols = cols;
        this.rows = rows;
        this.do((term) => term.write("", () => term.resize(cols, rows)));
    }

    /** Applies the console's colors and font again, as they change. */
    restyle = () => {
        if (this.term) Object.assign(this.term.options, {theme: theme(), fontFamily: property("--mono"), fontSize: fontSize()});
    };

    dispose() {
        this.disposed = true;
        offAppearance(this.restyle);
        this.term?.dispose();
        this.el.remove();
    }
}

/**
 * A color, as it is over another: xterm.js takes few that can be seen through.
 * @param {string} color
 * @param {string} ground
 */
function over(color, ground) {
    const c = /** @type {OffscreenCanvasRenderingContext2D} */ (new OffscreenCanvas(1, 1).getContext("2d"));
    for (c.fillStyle of [ground, color]) c.fillRect(0, 0, 1, 1);
    const [r, g, b] = c.getImageData(0, 0, 1, 1).data;
    return `rgb(${r}, ${g}, ${b})`;
}

/** The console's colors, for xterm.js. */
function theme() {
    const v = property;
    /** @type {Record<string, string>} */
    const t = {foreground: v("--fg"), background: v("--bg"), cursor: v("--fg"), cursorAccent: v("--bg"), selectionBackground: over(v("--selection"), v("--bg"))};
    ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"].forEach((name, i) => {
        t[name] = v(`--ansi-${i}`);
        t[`bright${name[0].toUpperCase()}${name.slice(1)}`] = v(`--ansi-${i + 8}`);
    });
    return t;
}
