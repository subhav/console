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

/** Output's text size, once it's been asked for: laying out output asks often. */
let size = 0;

/** The size of output's text, in px. */
export function fontSize() {
    return (size ||= parseFloat(property("--mono-size")));
}

/** The height of a line of output, in px. */
export function lineHeight() {
    return fontSize() * 1.45; // as in app.css
}

/** The colors of the text and the background, as #rrggbb. */
export function colors() {
    return {fg: hex(property("--fg")), bg: hex(property("--bg"))};
}

/**
 * CSS colors, whatever way they're written, as #rrggbb: as the browser draws
 * them, each over the last.
 * @param {string[]} layers
 */
export function hex(...layers) {
    if (layers.length === 1 && /^#[0-9a-f]{6}$/i.test(layers[0])) return layers[0];
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 1;
    const c = /** @type {CanvasRenderingContext2D} */ (canvas.getContext("2d"));
    for (c.fillStyle of layers) c.fillRect(0, 0, 1, 1);
    const [r, g, b] = c.getImageData(0, 0, 1, 1).data;
    return `#${[r, g, b].map((v) => v.toString(16).padStart(2, "0")).join("")}`;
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
    size = 0;
    changes.dispatchEvent(new Event("change"));
}

system.addEventListener("change", appearanceChanged);
