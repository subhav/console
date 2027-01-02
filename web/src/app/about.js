/**
 * What this is, and which build of it.
 */
import {html} from "lit";
import {until} from "lit/directives/until.js";
import {buildInfo} from "./app.js";
import {showInfo} from "../ui/dialog.js";

const SOURCE = "https://github.com/subhav/console";

/** @param {() => void} letLoose what clicking the balloon does (balloon.js) */
export async function showAbout(letLoose) {
    const build = buildInfo().then(buildText, () => "");
    const letGo = (/** @type {Event} */ e) => /** @type {Element} */ (e.target).closest("dialog")?.close("let go");
    const closed = await showInfo("about", "About Raggedy Console", html`
        <div class="logo" role="presentation" @click=${letGo}></div>
        <h2>Raggedy Console</h2>
        <p class="build">${until(build, "\u00a0" /* room for it */)}</p>
        <p>A terminal that works like a notebook.</p>
        <p>Free software, with no warranty, under the
            <a class="link web" href="${SOURCE}/blob/HEAD/LICENSE" target="_blank" rel="noopener noreferrer">GNU GPL, version 3</a>.</p>
        <p><a class="link web" href=${SOURCE} target="_blank" rel="noopener noreferrer">Source code</a></p>`);
    if (closed === "let go") letLoose();
}

/**
 * Which build it is: the commit, and when that was.
 * @param {import("./app-protocol").Build} build
 */
function buildText({revision, time, modified}) {
    if (!revision) return "Development build";
    const date = time && new Date(time).toLocaleDateString(undefined, {dateStyle: "medium"});
    return [`Build ${revision.slice(0, 7)}${modified ? ", modified" : ""}`, date].filter(Boolean).join(" \u00b7 ");
}
