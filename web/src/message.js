const decoder = new TextDecoder();

/**
 * What the app says in a message, in JSON: as text, or in one of Wails' streams,
 * which has only bytes.
 * @param {MessageEvent} e
 */
export function readMessage({data}) {
    return JSON.parse(typeof data === "string" ? data : decoder.decode(data));
}
