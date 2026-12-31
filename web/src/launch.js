/**
 * What the app told the page as it opened it (Launch, in app-protocol.d.ts), and what
 * the page saves for when it reloads. Both are in sessionStorage, which each tab or
 * window has its own of.
 *
 * @typedef {import("./app-protocol").Launch} Launch
 * @typedef {import("./app-protocol").Place} Place
 */

/** Decodes a launch from the page's address. @param {string} query @returns {Launch} */
export function parseLaunch(query) {
    const params = new URLSearchParams(query);
    const said = (/** @type {string} */ name) => params.get(name) ?? "";
    return {
        token: said("token"),
        app: /** @type {Launch["app"]} */ (said("app")),
        local: said("local"),
        accent: said("accent"),
        material: /** @type {Launch["material"]} */ (said("material")),
        gtk3: params.has("gtk3"),
        contrast: params.has("contrast"),
        vscode: params.has("vscode"),
        text: Number(said("text")),
        place: parsePlace(query),
    };
}

/** Encodes one, leaving out what's empty, but for the token. @param {Launch} launch */
export function launchQuery({token, place, ...rest}) {
    const params = new URLSearchParams({token});
    for (const [name, value] of Object.entries({...rest, ...place})) {
        if (value) params.set(name, value === true ? "" : String(value));
    }
    return String(params);
}

/**
 * What this page was launched with. The app opens it with a URL like
 * http://localhost:14501/#token=... The first call moves that out of the address
 * bar and into sessionStorage, so the token isn't left in history or bookmarks.
 */
export function launched() {
    const query = location.hash.slice(1);
    if (new URLSearchParams(query).has("token")) {
        const launch = parseLaunch(query);
        sessionStorage.setItem("launch", JSON.stringify(launch));
        savePlaces([launch.place], 0);
        history.replaceState(null, "", location.pathname + location.search);
    }
    const kept = sessionStorage.getItem("launch");
    return kept ? /** @type {Launch} */ (JSON.parse(kept)) : parseLaunch("");
}

/** Saves changes to it, for when the page reloads. @param {Partial<Launch>} changes */
export function updateLaunch(changes) {
    sessionStorage.setItem("launch", JSON.stringify({...launched(), ...changes}));
}

/** What savePlaces kept. @returns {{places: Place[], front: number}} */
export function savedPlaces() {
    launched();
    const saved = (/** @type {string} */ name) => JSON.parse(sessionStorage.getItem(name) ?? "null");
    return {places: saved("places") ?? [{}], front: saved("front") ?? 0};
}

/**
 * Keeps the consoles the window shows, in order, and which is in front, so that
 * a reload attaches to their sessions again.
 * @param {Place[]} places
 * @param {number} front
 */
export function savePlaces(places, front) {
    sessionStorage.setItem("places", JSON.stringify(places));
    sessionStorage.setItem("front", String(front));
}

const PLACE = /** @type {const} */ (["host", "to", "dir", "shell", "run", "session"]);

/** Encodes a place, for the app. @param {Place} place */
export function placeQuery(place) {
    const params = new URLSearchParams();
    for (const name of PLACE) if (place[name]) params.set(name, place[name]);
    return String(params);
}

/** Decodes one. @param {string} query @returns {Place} */
export function parsePlace(query) {
    const params = new URLSearchParams(query);
    /** @type {Place} */
    const place = {};
    for (const name of PLACE) {
        const value = params.get(name);
        if (value) place[name] = value;
    }
    return place;
}
