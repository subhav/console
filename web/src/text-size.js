/**
 * The size of the consoles' text in the app's window: the one way to zoom
 * there, by keys, Ctrl and the wheel, or a trackpad's pinch. As a terminal's,
 * it's the text that's larger, not the tabs and bars. (A browser says a pinch
 * as Ctrl and the wheel, and if it's not taken, magnifies the whole page.)
 */
import {appearanceChanged, fontSize} from "./appearance.js";
import {keepTextSize, textSize} from "./app.js";

const MIN = 6;
const MAX = 48;
/** The most one event changes it by, in percent: a wheel's notch says 100 or more, a pinch a few. */
const STEP = 10;

export class TextSize {
    /**
     * @param {object} on
     * @param {(change: () => void) => void} on.steady makes the change, with what's in view left there
     * @param {(size: number) => void} on.keep for the next window; 0: the usual
     */
    constructor(on) {
        this.on = on;
        this.usual = fontSize();
        /** As pinched: the text's is this, to a whole px. */
        this.size = this.usual;
    }

    /** As it was, in a window before, or till the page reloaded; and from now on, by the wheel. */
    start() {
        this.set(textSize() || this.usual);
        addEventListener("wheel", (e) => {
            if (!e.ctrlKey) return;
            e.preventDefault();
            e.stopPropagation();
            this.set(this.size * Math.exp(-Math.max(-STEP, Math.min(STEP, e.deltaY)) / 100));
        }, {capture: true, passive: false});
    }

    get changed() {
        return fontSize() !== this.usual;
    }

    /** @param {number} px */
    by(px) {
        this.set(fontSize() + px);
    }

    reset() {
        this.set(this.usual);
    }

    /** @param {number} to */
    set(to) {
        this.size = Math.max(MIN, Math.min(MAX, to));
        const size = Math.round(this.size);
        if (size === fontSize()) return;
        this.on.steady(() => document.documentElement.style.setProperty("--mono-size", `${size}px`));
        appearanceChanged();
        const kept = this.changed ? size : 0;
        keepTextSize(kept);
        this.on.keep(kept);
    }
}
