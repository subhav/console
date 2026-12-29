/**
 * A picture of a tab as it is out of the strip, for the app to show where the
 * page can't: outside the window. The browser draws it, as an image with
 * the tab's elements and the page's own style sheets in it.
 */

/** Room around it for its shadow, in px. */
const ROOM = 32;

const dark = matchMedia("(prefers-color-scheme: dark)");

/** @type {Promise<string[]> | undefined} */
let sheets;

/**
 * The page's style sheets, as they're written: a rule's cssText leaves out
 * some of one with variables. An image isn't asked about dark colors as the page is.
 */
async function styles() {
    sheets ??= Promise.all([...document.styleSheets].flatMap(({href}) => href ? fetch(href).then((r) => r.text()) : []));
    return (await sheets).join("\n").replaceAll(`@media ${dark.media}`, dark.matches ? "@media all" : "@media not all");
}

/** The icons in copy, a tab's, are given to it, as an image can't load them. @param {Element} tab @param {Element} copy */
async function bringIcons(tab, copy) {
    const icons = tab.querySelectorAll(".symbol");
    const copies = /** @type {NodeListOf<HTMLElement>} */ (copy.querySelectorAll(".symbol"));
    await Promise.all([...copies].map(async (icon, i) => {
        const url = /^url\("(.*)"\)$/.exec(getComputedStyle(icons[i]).maskImage)?.[1];
        if (url) icon.style.maskImage = `url("data:image/svg+xml,${encodeURIComponent(await (await fetch(url)).text())}")`;
    }));
}

/**
 * @param {HTMLElement} tab in the strip
 * @param {number} width it has out of it
 * @returns {Promise<{png: string, left: number, top: number}>} in base64, as large as on the screen; and where in it the tab is
 */
export async function tabPicture(tab, width) {
    const root = document.documentElement;
    const style = document.createElement("style");
    style.textContent = await styles();
    const bar = document.createElement("rag-tabs"); // not of this document's: only its styles are wanted
    bar.style.cssText = "display: block; height: auto; padding: 0; background: none; box-shadow: none; border: 0; border-image: none";
    const strip = document.createElement("div");
    strip.className = "strip dragging";
    strip.style.cssText = "margin: 0; padding: 0";
    const piece = /** @type {HTMLElement} */ (tab.cloneNode(true));
    piece.className = "tab front dragged out";
    piece.style.cssText = `left: ${ROOM}px; top: ${ROOM}px; width: ${width}px; height: ${tab.offsetHeight}px`;
    await bringIcons(tab, piece);
    strip.append(piece);
    bar.append(strip);

    const [w, h] = [width + 2 * ROOM, tab.offsetHeight + 2 * ROOM];
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", root.className);
    svg.setAttribute("style", root.style.cssText);
    svg.setAttribute("width", String(w));
    svg.setAttribute("height", String(h));
    const page = document.createElementNS(svg.namespaceURI, "foreignObject");
    page.setAttribute("width", "100%");
    page.setAttribute("height", "100%");
    page.append(style, bar);
    svg.append(page);

    const image = new Image();
    image.src = `data:image/svg+xml,${encodeURIComponent(new XMLSerializer().serializeToString(svg))}`;
    await image.decode();
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(w * devicePixelRatio);
    canvas.height = Math.round(h * devicePixelRatio);
    canvas.getContext("2d")?.drawImage(image, 0, 0, canvas.width, canvas.height);
    return {png: canvas.toDataURL("image/png").split(",")[1], left: ROOM, top: ROOM};
}
