/**
 * What goes with a question, besides its words: files of the user's own
 * machine, pictures, and long pastes. The agent gets what's in them, not a
 * path: it has the host's files by itself, and these may not be there.
 *
 * @typedef {{name: string, text: string}} TextFile
 * @typedef {{name: string, mimeType: string, data: string}} Picture data is in base64
 * @typedef {TextFile | Picture} Attachment
 *
 * @typedef {{type: string, text?: string, mimeType?: string, data?: string, uri?: string | null, resource?: {uri: string, text?: string}}} Content of a message
 */

/** A paste of more than this is a file, so that the question can still be seen. */
const PASTE = {lines: 30, characters: 3000};
/** What a text may have in it, in bytes: about what fits an agent's memory, with room to work. */
const TEXT = 400_000;
/** What a picture may: in bytes, which is less than models take of base64, and on a side. */
const PICTURE = {bytes: 3_500_000, side: 2000};
/** The kinds that models take. */
const PICTURES = ["image/png", "image/jpeg", "image/gif", "image/webp"];

/** @param {string} text that's pasted */
export function isLong(text) {
    return text.length > PASTE.characters || text.split("\n").length > PASTE.lines;
}

/** How much there is of it, in words. @param {Attachment} a */
export function sizeOf(a) {
    if (!("text" in a)) return "";
    const lines = a.text.replace(/\n$/, "").split("\n").length;
    return `${lines.toLocaleString()} ${lines === 1 ? "line" : "lines"}`;
}

/**
 * The picture that a part of what the agent sends is, if it is one: as such,
 * or, as Codex has some, a link with all of it in its address.
 * @param {Content} content @param {string} name
 * @returns {Picture | null}
 */
export function pictureOf({type, mimeType = "", data, uri}, name) {
    if (type === "image" && data) return {name, mimeType, data};
    const [, kind, inside] = type === "resource_link" && /^data:(image\/[\w.+-]+);base64,(.+)$/s.exec(uri ?? "") || [];
    return inside ? {name, mimeType: kind, data: inside} : null;
}

/** @param {Picture} p */
export const urlOf = (p) => `data:${p.mimeType};base64,${p.data}`;

/**
 * Reads a file, or says why it can't go with a question.
 * @param {File} file
 * @returns {Promise<Attachment>}
 */
export async function attach(file) {
    const {name, type, size} = file;
    if (type.startsWith("image/") && type !== "image/svg+xml") return picture(file);
    if (size > TEXT) throw new Error(`${name} is too large to attach. Put it on the agent’s host, and say where it is.`);
    const bytes = await file.arrayBuffer().catch(() => {
        throw new Error(`Couldn’t read ${name}.`); // a folder, say
    });
    try {
        const text = new TextDecoder("utf-8", {fatal: true}).decode(bytes);
        if (!text.includes("\0")) return {name, text};
    } catch {}
    throw new Error(`${name} isn’t text or a picture. Put it on the agent’s host, and say where it is.`);
}

/** Reads a picture, made smaller if models wouldn't take it. @param {File} file @returns {Promise<Picture>} */
async function picture(file) {
    const image = await createImageBitmap(file).catch(() => {
        throw new Error(`Couldn’t read ${file.name}.`);
    });
    const by = Math.min(1, PICTURE.side / Math.max(image.width, image.height));
    /** @type {Blob} */
    let blob = file;
    if (by < 1 || file.size > PICTURE.bytes || !PICTURES.includes(file.type)) {
        const canvas = new OffscreenCanvas(Math.round(image.width * by), Math.round(image.height * by));
        canvas.getContext("2d")?.drawImage(image, 0, 0, canvas.width, canvas.height);
        blob = await canvas.convertToBlob();
        if (blob.size > PICTURE.bytes) blob = await canvas.convertToBlob({type: "image/jpeg", quality: 0.85});
    }
    image.close();
    const url = await new Promise((resolve) => {
        const reader = new FileReader();
        reader.onload = () => resolve(reader.result);
        reader.readAsDataURL(blob);
    });
    return {name: file.name, mimeType: blob.type, data: url.slice(url.indexOf(",") + 1)};
}

/** How a text is addressed, which is not to be a path. @param {string} name */
const uriOf = (name) => `console:file/${encodeURIComponent(name)}`;
/** @param {string} uri */
const nameOf = (uri) => decodeURIComponent(uri.replace(/^console:(file\/)?/, ""));

/**
 * How the agent is told of it.
 * @param {Attachment} a
 * @param {boolean} embeds whether it takes texts by themselves
 */
export function blockOf(a, embeds) {
    if (!("text" in a)) return {type: "image", mimeType: a.mimeType, data: a.data};
    const uri = uriOf(a.name);
    return embeds ? {type: "resource", resource: {uri, mimeType: "text/plain", text: a.text}}
        : {type: "text", text: `<context ref="${uri}">\n${a.text}\n</context>`};
}

/**
 * What a part of a question was, as it was sent (blockOf), or as agents keep
 * them: a text as its address, and what was in it, together or apart.
 * @param {Content} content
 * @returns {{text: string} | {file: Attachment} | null} null for no more than an address
 */
export function partOf(content) {
    const {type, text = "", resource} = content;
    if (resource) return {file: {name: nameOf(resource.uri), text: resource.text ?? ""}};
    const file = pictureOf(content, "Picture");
    if (file) return {file};
    if (/^console:\S+$/.test(text)) return null;
    const [, uri, inside] = /^(?:console:\S+)?\s*<context ref="(console:[^"]+)">\n([\s\S]*)\n<\/context>\s*$/.exec(text) ?? [];
    if (uri) return {file: {name: nameOf(uri), text: inside}};
    return type === "text" ? {text} : null;
}
