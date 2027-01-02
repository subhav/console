/**
 * How the console looks, as its style sheets say, for what isn't drawn by
 * them: whether it's dark, its colors, and the size of its text. app.css
 * follows the system's light or dark; a style sheet after it, as the VS Code
 * extension's, may set color-scheme and the colors its own way, and say so,
 * as they change, with appearanceChanged.
 */

const system = matchMedia("(prefers-color-scheme: dark)");
const changes = new EventTarget();

const root = () => getComputedStyle(document.documentElement);

export function dark() {
    const scheme = root().colorScheme;
    return scheme === "dark" || scheme !== "light" && system.matches;
}

/**
 * The value of a custom property, such as "--mono".
 * @param {string} name
 */
export function property(name) {
    return root().getPropertyValue(name).trim();
}

/** Output's text size, and how far apart its lines are, once they've been asked for: laying out output asks often. */
let size = 0, spacing = 0;

/** The size of output's text, in px. */
export function fontSize() {
    return (size ||= parseFloat(property("--mono-size")));
}

/** The height of a line of output, in px. */
export function lineHeight() {
    return fontSize() * (spacing ||= parseFloat(property("--line-spacing")));
}

/** The colors of the text and the background, as #rrggbb. */
export function colors() {
    return {fg: hex("var(--fg)"), bg: hex("var(--bg)")};
}

/**
 * CSS colors, whatever way they're written, as #rrggbb: as the browser draws
 * them, each over the last.
 * @param {string[]} layers
 */
export function hex(...layers) {
    const el = document.documentElement.appendChild(document.createElement("i"));
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 1;
    const c = /** @type {CanvasRenderingContext2D} */ (canvas.getContext("2d"));
    for (el.style.color of layers) {
        c.fillStyle = getComputedStyle(el).color;
        c.fillRect(0, 0, 1, 1);
    }
    el.remove();
    const [r, g, b] = c.getImageData(0, 0, 1, 1).data;
    return `#${[r, g, b].map((v) => v.toString(16).padStart(2, "0")).join("")}`;
}

/** Calls f as the system turns light or dark. @param {() => void} f */
export function onSystem(f) {
    system.addEventListener("change", f);
}

/**
 * Calls f as the appearance changes.
 * @param {() => void} f
 */
export function onAppearance(f) {
    changes.addEventListener("change", f);
}

/**
 * Stops calling f.
 * @param {() => void} f
 */
export function offAppearance(f) {
    changes.removeEventListener("change", f);
}

/** To call once style sheets have changed how the console looks. */
export function appearanceChanged() {
    size = spacing = 0;
    document.documentElement.classList.toggle("dark", dark());
    changes.dispatchEvent(new Event("change"));
}

system.addEventListener("change", appearanceChanged);
