/**
 * What the app launched the page with (Launch, in app-protocol.d.ts), and what the
 * page keeps for when it reloads. Both are in sessionStorage, as they're this tab's
 * or window's alone.
 *
 * @typedef {import("./app-protocol").Launch} Launch
 * @typedef {import("./app-protocol").Place} Place
 */

/** @param {string} query @returns {Launch} */
export function launchOf(query) {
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
        place: placeOf(query),
    };
}

/** The query launchOf reads it from. @param {Launch} launch */
export function launchQuery({token, place, ...rest}) {
    const said = Object.entries({...rest, ...place}).filter(([, value]) => value);
    return String(new URLSearchParams([["token", token], ...said.map(([name, value]) => [name, value === true ? "" : String(value)])]));
}

/**
 * The page's. The app prints a URL like http://localhost:14501/#token=..., and
 * it's moved out of the address bar, so that the token isn't left in history or
 * bookmarks.
 */
export function launched() {
    const query = location.hash.slice(1);
    if (new URLSearchParams(query).has("token")) {
        const launch = launchOf(query);
        sessionStorage.setItem("launch", JSON.stringify(launch));
        savePlaces([launch.place], {panes: [0], fronts: [0]});
        history.replaceState(null, "", location.pathname + location.search);
    }
    const kept = sessionStorage.getItem("launch");
    return kept ? /** @type {Launch} */ (JSON.parse(kept)) : launchOf("");
}

/** Keeps what has changed since. @param {Partial<Launch>} changes */
export function relaunch(changes) {
    sessionStorage.setItem("launch", JSON.stringify({...launched(), ...changes}));
}

/** What savePlaces kept. @returns {{places: Place[], panes: number[], fronts: number[]}} */
export function savedPlaces() {
    launched();
    const saved = (/** @type {string} */ name) => JSON.parse(sessionStorage.getItem(name) ?? "null");
    return {places: saved("places") ?? [{}], panes: [0], fronts: [0], ...saved("shown")};
}

/**
 * @param {Place[]} places
 * @param {{panes: number[], fronts: number[]}} shown which pane each is in, and
 *     which are in front, the last the one with the focus
 */
export function savePlaces(places, shown) {
    sessionStorage.setItem("places", JSON.stringify(places));
    sessionStorage.setItem("shown", JSON.stringify(shown));
}

const PLACE = /** @type {const} */ (["host", "to", "dir", "shell", "session", "agent"]);

/** A place, as the app has it. @param {Place} place */
export function placeQuery(place) {
    return String(new URLSearchParams(PLACE.flatMap((name) => place[name] ? [[name, place[name]]] : [])));
}

/** The place placeQuery made this of. @param {string} query @returns {Place} */
export function placeOf(query) {
    const params = new URLSearchParams(query);
    return Object.fromEntries(PLACE.flatMap((name) => params.get(name) ? [[name, params.get(name)]] : []));
}
