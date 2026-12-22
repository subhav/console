/**
 * The screen of a program that uses the full screen (the alternate screen,
 * as vim, top and htop do), drawn in its command's output by xterm.js,
 * which is loaded the first time one is needed.
 *
 * It draws, and answers for the terminal: its replies to the program's
 * queries, and the mouse, while the program asks for it, go to onData.
 * Keys don't: they go to the program from the raw input, as they do to any
 * program reading keys (console.js), so the app's keys work the same. Its
 * size is the scroller's to set (scroller.js): the view's height, below the
 * command's input.
 */

import {fontSize, lineHeight, offAppearance, onAppearance, property} from "./appearance.js";

export class Screen {
    constructor() {
        this.el = document.createElement("div");
        this.el.className = "screen";
        /** @type {import("@vendor/xterm").Terminal | null} */
        this.term = null;
        /** What was written before xterm.js loaded. */
        this.pending = "\x1b[?1049h";
        this.cols = 80;
        this.rows = 24;
        this.disposed = false;
        /** @type {(data: string) => void} what the terminal sends the program */
        this.onData = () => {};
        /** Settles once it draws, or would have but for being disposed. */
        this.ready = import("@vendor/xterm").then(({Terminal}) => {
            if (this.disposed) return;
            const term = new Terminal({
                cols: this.cols,
                rows: this.rows,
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
            term.write(this.pending);
            this.pending = "";
            this.term = term;
            onAppearance(this.restyle);
        });
    }

    /** @param {string} data */
    write(data) {
        if (this.term) this.term.write(data);
        else this.pending += data;
    }

    /**
     * How many rows fit in a height, in px.
     * @param {number} height
     */
    rowsFor(height) {
        const drawn = this.term?.element?.querySelector(".xterm-screen");
        const line = drawn instanceof HTMLElement && drawn.offsetHeight ? drawn.offsetHeight / this.rows : lineHeight();
        return Math.max(5, Math.floor(height / line));
    }

    /**
     * @param {number} cols
     * @param {number} rows
     */
    resize(cols, rows) {
        this.cols = cols;
        this.rows = rows;
        this.term?.resize(cols, rows);
    }

    /** Takes the console's look again, as it changes. */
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

/** The console's colors, for xterm.js. */
function theme() {
    const v = property;
    /** @type {Record<string, string>} */
    const t = {foreground: v("--fg"), background: v("--bg"), cursor: v("--fg"), cursorAccent: v("--bg"), selectionBackground: v("--selected")};
    ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"].forEach((name, i) => {
        t[name] = v(`--ansi-${i}`);
        t[`bright${name[0].toUpperCase()}${name.slice(1)}`] = v(`--ansi-${i + 8}`);
    });
    return t;
}
