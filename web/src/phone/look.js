/**
 * Which phone it is, for what the style sheet can't do: words, as its own apps
 * have them.
 */
import {titleCase} from "../ui/platform.js";

export const IOS = typeof navigator !== "undefined" && /iPhone|iPad/.test(navigator.userAgent);

/**
 * What a button or a menu says: an iPhone's "Copy Output", and Android's "Copy
 * output".
 * @param {string} text as Android has it
 */
export const label = (text) => IOS ? titleCase(text) : text;

/** The computer, as the phone reaches it: by name, "devbox", if it has one. */
export const computer = () => /^[\d.]+$|^\[/.test(location.hostname) ? location.hostname : location.hostname.split(".")[0];
