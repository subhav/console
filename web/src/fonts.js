/**
 * Block and box-drawing characters that fit the console's font.
 *
 * Programs that draw bars and boxes fill the columns they're told fit, as
 * if each character took one cell. A character the console's font lacks
 * comes from another font, of another width, and the line overruns and
 * wraps: a progress bar with Consolas, which has few block elements (none
 * of the eighths, ▉▊▋▍▎▏), flashes between one line and two. So these come
 * from Cascadia Mono, which has them all, scaled to the font's width, as
 * "Console Blocks" (app.css puts it first for them). Without Cascadia
 * Mono, nothing changes.
 *
 * @license GPL-3.0
 */

/** Block elements and box drawing. */
const RANGE = "U+2500-259F";
const SOURCE = 'local("Cascadia Mono"), local("Cascadia Mono Regular"), local("CascadiaMono-Regular")';

/**
 * Adds "Console Blocks", sized so its characters are as wide as the
 * console font's (--mono's) digits, if Cascadia Mono is there.
 */
export async function matchBlocks() {
    const measured = new FontFace("Console Blocks Measured", SOURCE, {unicodeRange: RANGE});
    try {
        await measured.load();
    } catch {
        return; // not installed
    }
    document.fonts.add(measured);
    const mono = getComputedStyle(document.documentElement).getPropertyValue("--mono").replace(/"Console Blocks",\s*/, "");
    // At the size the console uses (app.css), as glyphs' widths are
    // rounded at each size.
    const want = width("0", `13px ${mono}`);
    const have = width("█", '13px "Console Blocks Measured"');
    document.fonts.delete(measured);
    if (!want || !have) return;
    // sizeAdjust: Chromium's, Firefox's and Safari's, not yet in TypeScript's types.
    // A hair narrow, if not exact: a line a hair short fits, one long wraps.
    const descriptors = /** @type {FontFaceDescriptors} */ ({unicodeRange: RANGE, sizeAdjust: `${(99.9 * want) / have}%`});
    const face = new FontFace("Console Blocks", SOURCE, descriptors);
    await face.load();
    for (const f of document.fonts) if (f.family === '"Console Blocks"' || f.family === "Console Blocks") document.fonts.delete(f);
    document.fonts.add(face);
}

/**
 * The width of a character in font, from a long run of it.
 * @param {string} ch
 * @param {string} font
 */
function width(ch, font) {
    const e = document.createElement("span");
    e.style.cssText = `font: ${font}; white-space: pre; position: absolute; visibility: hidden`;
    e.textContent = ch.repeat(200);
    document.body.append(e);
    const w = e.getBoundingClientRect().width / 200;
    e.remove();
    return w;
}
