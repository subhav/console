/**
 * Web pages that programs on another host serve on its localhost: the app
 * forwards their ports, so that they open here.
 */
import {forwardPort} from "./app.js";

/** @typedef {import("./app-protocol").Place} Place */

/**
 * The port an address is on, of the machine it's opened on; 0 if it's
 * another's. 0.0.0.0 is what servers say that listen for any.
 * @param {string} address
 */
export function localPort(address) {
    const url = URL.parse(address);
    if (!url || !/^https?:$/.test(url.protocol) || !/(^|\.)localhost$|^(127\.0\.0\.1|0\.0\.0\.0|\[::1?\])$/.test(url.hostname)) return 0;
    return Number(url.port) || (url.protocol === "https:" ? 443 : 80);
}

/**
 * The local addresses a page is to go on to, as one to sign in on does, with
 * the program that asked waiting there (redirect_uri=).
 * @param {string} address
 */
function goesOnTo(address) {
    return [...URL.parse(address)?.searchParams.values() ?? []].filter(localPort);
}

/**
 * Whether opening an address that's from another host needs a port forwarded.
 * @param {string} address
 */
export function needsPort(address) {
    return localPort(address) > 0 || goesOnTo(address).length > 0;
}

/**
 * Has an address that's from another host lead there, from here.
 * @param {Place} place on that host
 * @param {string} address
 * @returns {Promise<{address: string, note: string}>} what it is here; and
 *     what to tell the user, if anything
 */
export async function forward(place, address) {
    const port = localPort(address);
    if (port) {
        const {here, new: isNew} = await forwardPort(place.host, port);
        const url = new URL(address);
        if (/^(0\.0\.0\.0|\[::\])$/.test(url.hostname)) url.hostname = "localhost";
        if (here !== port) url.port = String(here);
        const as = here === port ? "" : `, as ${here} here`;
        return {address: url.href, note: isNew ? `Forwarding port ${port} from ${place.to}${as}` : ""};
    }
    // The page is told where to go on to by the program, so it has to be there;
    // and it's still worth opening, if it can't be.
    const notes = await Promise.all(goesOnTo(address).map(localPort).map(async (port) => {
        try {
            const {here} = await forwardPort(place.host, port);
            return here === port ? "" : `Port ${port} is taken here, so that page can't get back to ${place.to}`;
        } catch (e) {
            console.warn(e);
            return ""; // it may only look like one
        }
    }));
    return {address, note: notes.find(Boolean) ?? ""};
}
