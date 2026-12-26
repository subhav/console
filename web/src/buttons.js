/**
 * For a button's mousedown: clicking it leaves the focus where the user
 * types, as the platform's toolbars do.
 * @param {Event} e
 */
export function keepFocus(e) {
    e.preventDefault();
}
