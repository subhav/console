/**
 * What this is, and which build of it: a dialog in the window, as WinUI's
 * and GNOME's own are, closed as theirs are.
 */
import {html, render} from "lit";
import {buildInfo} from "./app.js";
import {symbol} from "./icons.js";
import {menuText} from "./platform.js";

const SOURCE = "https://github.com/subhav/console";

/** @param {() => void} letLoose what clicking the balloon does (balloon.js) */
export function showAbout(letLoose) {
    const dialog = document.createElement("dialog");
    dialog.className = "dialog about";
    dialog.setAttribute("aria-label", menuText("About Raggedy Console"));
    dialog.setAttribute("closedby", "any"); // Esc, or a click elsewhere
    dialog.tabIndex = -1;
    const letGo = () => {
        dialog.close();
        letLoose();
    };
    const draw = (/** @type {string} */ build) => render(html`
        <form method="dialog" class="window-buttons"><button class="close" aria-label="Close">${symbol("close-window")}</button></form>
        <div class="logo" role="presentation" @click=${letGo}></div>
        <h1>Raggedy Console</h1>
        <p class="build">${build}</p>
        <p>A shell with a GUI, not a terminal emulator.</p>
        <p>Free software, with no warranty, under the
            <a class="link web" href="${SOURCE}/blob/HEAD/LICENSE" target="_blank" rel="noopener noreferrer">GNU GPL, version 3</a>.</p>
        <p><a class="link web" href=${SOURCE} target="_blank" rel="noopener noreferrer">Source code</a></p>
        <form method="dialog" class="buttons"><button>Close</button></form>`, dialog);
    draw("\u00a0"); // room for it
    buildInfo().then(buildText, () => "").then(draw);
    dialog.addEventListener("close", () => dialog.remove());
    document.body.append(dialog);
    dialog.showModal();
    dialog.focus(); // not what's first in it, which would have a ring around it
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
