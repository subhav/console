/**
 * What this is, and which build of it: a dialog, over the page.
 */
import {html, render} from "lit";
import {buildInfo} from "./app.js";
import {menuText} from "./platform.js";

const SOURCE = "https://github.com/subhav/console";

export function showAbout() {
    const dialog = document.createElement("dialog");
    dialog.className = "about";
    dialog.setAttribute("aria-label", menuText("About Raggedy Console"));
    dialog.setAttribute("closedby", "any"); // Esc, or a click elsewhere
    const draw = (/** @type {string} */ build) => render(html`
        <div class="logo" role="presentation"></div>
        <h1>Raggedy Console</h1>
        <p class="build">${build}</p>
        <p>A shell with a GUI, not a terminal emulator.</p>
        <p>Free software, with no warranty, under the
            <a class="link web" href="${SOURCE}/blob/main/LICENSE" target="_blank" rel="noopener noreferrer">GNU GPL, version 3</a>.</p>
        <p><a class="link web" href=${SOURCE} target="_blank" rel="noopener noreferrer">Source code</a></p>
        <form method="dialog"><button autofocus>Close</button></form>`, dialog);
    draw("\u00a0"); // room for it
    buildInfo().then(buildText, () => "").then(draw);
    dialog.addEventListener("close", () => dialog.remove());
    document.body.append(dialog);
    dialog.showModal();
}

/**
 * Which build it is: the commit, and when that was.
 * @param {import("./app.js").Build} build
 */
export function buildText({revision, time, modified}) {
    if (!revision) return "Development build";
    const date = time && new Date(time).toLocaleDateString(undefined, {dateStyle: "medium"});
    return [`Build ${revision.slice(0, 7)}${modified ? ", modified" : ""}`, date].filter(Boolean).join(" \u00b7 ");
}
