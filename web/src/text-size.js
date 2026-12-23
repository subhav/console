/**
 * The size of the consoles' text in the app's window, which pinching a
 * trackpad changes, or Ctrl and the wheel, and Ctrl-0 puts back: a terminal's
 * text, not its tabs and bars. A browser says a pinch as Ctrl and the wheel,
 * and if it's not taken, magnifies the whole page.
 */
import {appearanceChanged, fontSize} from "./appearance.js";
import {matches} from "./keys.js";

const MIN = 6;
const MAX = 48;
/** The most one event changes it by, in percent: a wheel's notch says 100 or more, a pinch a few. */
const STEP = 10;

/** @param {(change: () => void) => void} steady makes the change, with what's in view left there */
export function textSizing(steady) {
    const usual = fontSize();
    /** As pinched: the text's is this, to a whole px. */
    let size = Number(sessionStorage.getItem("text-size")) || usual;
    const set = (/** @type {number} */ to) => {
        size = Math.max(MIN, Math.min(MAX, to));
        if (Math.round(size) === fontSize()) return;
        steady(() => document.documentElement.style.setProperty("--mono-size", `${Math.round(size)}px`));
        sessionStorage.setItem("text-size", String(Math.round(size))); // for if the page reloads
        appearanceChanged();
    };
    set(size);
    addEventListener("wheel", (e) => {
        if (!e.ctrlKey) return;
        e.preventDefault();
        e.stopPropagation();
        set(size * Math.exp(-Math.max(-STEP, Math.min(STEP, e.deltaY)) / 100));
    }, {capture: true, passive: false});
    // Besides the window's zoom, which it puts back too (window.js).
    addEventListener("keydown", (e) => {
        if (matches(e, "Mod-0")) set(usual);
    });
}
