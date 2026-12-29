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
 * Waits till one that's been closed is out of sight: it may fade.
 * @param {HTMLElement} closed
 */
export async function gone(closed) {
    await Promise.allSettled(closed.getAnimations().map((a) => a.finished));
}
