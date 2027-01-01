/**
 * What the browser has no event for: something pressed, moved, and let go.
 * Its own drag and drop is for data, with a picture that it draws.
 */

/** How far a pressed pointer moves, in px, before it drags. Until then it may be a click. */
const LEAST = 5;

/**
 * Follows the pointer from a press until it's let go. The element pressed has
 * the pointer meanwhile, out of the window too. It may move or go: the window
 * is what's listened to.
 * @param {PointerEvent} press as it's handled
 * @param {object} on
 * @param {() => void} [on.start]
 * @param {(e: PointerEvent) => void} on.move
 * @param {(e: PointerEvent, dropped: boolean) => void} on.done if it had started: let go, or else called off
 * @param {number} [least] how far it moves first
 * @returns {() => void} what lets go of the pointer, if something else follows it from then on
 */
export function drag(press, {start, move, done}, least = LEAST) {
    const el = /** @type {Element} */ (press.currentTarget);
    const over = new AbortController();
    let started = false;
    /** @param {"pointermove" | "pointerup" | "pointercancel"} type @param {(e: PointerEvent) => void} then */
    const listen = (type, then) => addEventListener(type, (e) => e.pointerId === press.pointerId && then(e), {signal: over.signal});
    listen("pointermove", (e) => {
        if (!started) {
            if (Math.hypot(e.clientX - press.clientX, e.clientY - press.clientY) < least) return;
            started = true;
            el.setPointerCapture(e.pointerId); // not before: a click would be the element's, not what's in it
            start?.();
        }
        move(e);
    });
    for (const type of /** @type {const} */ (["pointerup", "pointercancel"])) listen(type, (e) => {
        over.abort();
        if (started) done(e, type === "pointerup");
    });
    return () => {
        over.abort();
        if (el.hasPointerCapture(press.pointerId)) el.releasePointerCapture(press.pointerId);
    };
}

/** @typedef {{at: DOMRect, look: Keyframe}} Look where something is, and how it's drawn, for what takes its place to go from */

/** @param {Element} el @returns {Look} */
export function lookOf(el) {
    const {backgroundColor, borderRadius, boxShadow} = getComputedStyle(el);
    return {at: el.getBoundingClientRect(), look: {backgroundColor, borderRadius, boxShadow}};
}
