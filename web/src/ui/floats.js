/**
 * What floats over the page, as it closes. The browser closes a popover by
 * itself as the user clicks elsewhere in the page, or presses Escape. But a menu
 * is also to close as they turn to something that isn't the page's: another
 * window, a menu of the system's, or this window, to move it. For each of
 * those the page is without the keyboard. A right-click has a menu of its own.
 */
addEventListener("blur", () => closeFloats());
addEventListener("contextmenu", (e) => closeFloats(/** @type {Node} */ (e.target)), true);

/** @param {Node} [at] what's been clicked: what it's in stays */
function closeFloats(at) {
    for (const open of /** @type {NodeListOf<HTMLElement>} */ (document.querySelectorAll(":popover-open"))) {
        if (!at || !open.contains(at)) open.hidePopover();
    }
}

/**
 * Puts one under a button: from its left, or in the right half of the window,
 * to its right. (As anchor() would, which an app on macOS 15 doesn't have.)
 * @param {HTMLElement} el
 * @param {HTMLElement} button
 */
export function placeUnder(el, button) {
    const {left, right, bottom, width} = button.getBoundingClientRect();
    const {clientWidth} = document.documentElement;
    Object.assign(el.style, {top: `${bottom}px`}, left < clientWidth / 2
        ? {left: `${left}px`, right: "auto", transformOrigin: `${width / 2}px 0`}
        : {left: "auto", right: `${clientWidth - right}px`, transformOrigin: `calc(100% - ${width / 2}px) 0`});
}

/**
 * Waits till one that's been closed is out of sight: it may fade.
 * @param {HTMLElement} closed
 */
export async function gone(closed) {
    await Promise.allSettled(closed.getAnimations().map((a) => a.finished));
}
