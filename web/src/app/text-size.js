/**
 * The size of the consoles' text in the app's window: the one way to zoom
 * there, by keys, Ctrl and the wheel, or a pinch. As a terminal's,
 * it's the text that's larger, not the tabs and bars. (A browser says a trackpad's
 * pinch as Ctrl and the wheel, and a touchscreen's as touches; and if it's not taken,
 * magnifies the whole page: it can't, only a part, be that a frame.) Text takes a while to lay out, so as it's pinched the
 * console is magnified as it is, and laid out once the fingers rest.
 */
import {appearanceChanged, fontSize} from "../console/appearance.js";
import {launched, updateLaunch} from "./launch.js";

const MIN = 6;
const MAX = 48;
/** The most one event changes it by, in percent: a wheel's notch says 100 or more, a pinch a few. */
const STEP = 10;
/** With no more of a pinch for this long, in ms, the fingers rest. */
const REST = 150;

export class TextSize {
    /**
     * @param {object} on
     * @param {(change: () => void, y?: number) => void} on.steady makes the change, with what's in view left there: at y, if it's given
     * @param {(by: number, y: number) => void} on.magnify draws the console so much larger than it's laid out, about y
     * @param {(size: number) => void} on.keep for the next window; 0: the usual
     */
    constructor(on) {
        this.on = on;
        this.usual = fontSize();
        /** The size asked for, which a pinch changes by fractions of a px. The text has the nearest whole one. */
        this.size = this.usual;
        /** @type {{y: number, rest: number} | null} the pinch under way: where it began, and the timer for its end */
        this.pinch = null;
    }

    /** Restores the size the last window had, or this one before it reloaded, and has the wheel change it. */
    start() {
        this.set(launched().text || this.usual);
        addEventListener("wheel", (e) => {
            if (!e.ctrlKey) return;
            e.preventDefault();
            e.stopPropagation();
            const size = this.size * Math.exp(-Math.max(-STEP, Math.min(STEP, e.deltaY)) / 100);
            if (Math.abs(e.deltaY) > STEP && !this.pinch) this.set(size); // a notch
            else this.pinchTo(size, e.clientY);
        }, {capture: true, passive: false});
        // Two fingers on a touchscreen; one scrolls. (touch-action keeps the browser from magnifying the page.)
        let from = {apart: 0, size: 0};
        addEventListener("touchstart", (e) => {
            if (e.touches.length !== 2) return;
            if (e.cancelable) e.preventDefault(); // scrolling as well, unless one finger has begun to
            from = {apart: between(e.touches).apart, size: this.size};
        }, {capture: true, passive: false});
        addEventListener("touchmove", (e) => {
            if (e.touches.length !== 2 || !from.apart) return;
            const {apart, y} = between(e.touches);
            this.pinchTo(from.size * apart / from.apart, y);
        }, {capture: true, passive: true});
    }

    /** @param {number} to @param {number} y where the pointer is */
    pinchTo(to, y) {
        this.size = limited(to);
        if (this.pinch) clearTimeout(this.pinch.rest);
        this.pinch = {y: this.pinch?.y ?? y, rest: window.setTimeout(() => this.set(this.size), REST)};
        this.on.magnify(this.size / fontSize(), this.pinch.y);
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

    /** The user's setting has changed, or been read again. @param {number} size */
    setUsual(size) {
        if (size === this.usual) return;
        this.usual = size;
        this.reset();
    }

    /** @param {number} to */
    set(to) {
        const {pinch} = this;
        this.size = limited(to);
        this.pinch = null;
        if (pinch) clearTimeout(pinch.rest);
        const size = Math.round(this.size);
        if (size === fontSize()) return pinch ? this.on.magnify(1, pinch.y) : undefined;
        this.on.steady(() => {
            if (pinch) this.on.magnify(1, pinch.y);
            document.documentElement.style.setProperty("--mono-size", `${size}px`);
        }, pinch?.y);
        appearanceChanged();
        const kept = this.changed ? size : 0;
        updateLaunch({text: kept});
        this.on.keep(kept);
    }
}

/** How far apart two fingers are, and how far down the middle of them is. @param {TouchList} touches */
const between = ([a, b]) => ({apart: Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY), y: (a.clientY + b.clientY) / 2});

/** @param {number} size */
const limited = (size) => Math.max(MIN, Math.min(MAX, size));
