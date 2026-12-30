/**
 * The phones that may use the console, if the settings have it: a dialog
 * with a code to pair one with, and those that are paired.
 */
import {html, nothing, render, svg} from "lit";
import {listPhones, pairingCode, unpair} from "./app.js";
import {menuText} from "./platform.js";
import {settings} from "./settings-file.js";

/** How often it looks for one that's just been paired, in ms. */
const OFTEN = 1500;

/** The light around a QR code that a camera needs, in its modules. */
const MARGIN = 4;

/** @param {() => void} set opens the settings, which have the address */
export function showPhones(set) {
    const dialog = document.createElement("dialog");
    dialog.className = "dialog phones";
    dialog.setAttribute("aria-label", menuText("Phones"));
    dialog.setAttribute("closedby", "any");
    dialog.tabIndex = -1;

    /** @type {import("./app-protocol").Phone[]} */
    let phones = [];
    /** @type {Awaited<ReturnType<typeof pairingCode>> | null} null once it's used, or has expired */
    let code = null;
    let status = "\u00a0";

    const draw = () => render(html`
        <h1>Phones</h1>
        <p>Scan this with a phone to use your sessions from there. Whoever has the phone can run commands as you.</p>
        ${settings.phoneAddress ? html`<div class="code">${code ? codeOf(code) : html`<span role="status">${status}</span><button class="plain" @click=${renew}>${menuText("Show a new code")}</button>`}</div>` : html`<p>Phones reach this computer at a private https address, such as Tailscale has. <button class="plain" @click=${() => {
            dialog.close();
            set();
        }}>${menuText("Set the address")}</button></p>`}
        ${phones.length ? html`<h2>Paired</h2>` : nothing}
        ${phones.map(({id, name, paired}) => html`<div class="phone">
            <span>${name}</span><span class="date">${new Date(paired).toLocaleDateString(undefined, {dateStyle: "medium"})}</span>
            <button class="plain" aria-label=${`Remove ${name}`} @click=${() => attempt(async () => {
                await unpair(id);
                await refresh();
            })}>Remove</button>
        </div>`)}
        <form method="dialog" class="buttons"><button>Close</button></form>`, dialog);

    /** Does something that asks the app, or says why not. @param {() => Promise<void>} what */
    const attempt = async (what) => {
        try {
            await what();
        } catch (e) {
            code = null;
            status = e instanceof Error ? e.message : String(e);
        }
        draw();
    };
    const refresh = async () => {
        const had = new Set(phones.map((p) => p.id));
        phones = await listPhones();
        const added = phones.find((p) => !had.has(p.id));
        if (code && added) {
            code = null;
            status = `Paired: ${added.name}`;
        } else if (code && Date.now() > code.until) {
            code = null;
            status = "The code has expired.";
        }
    };
    const renew = () => attempt(async () => {
        code = await pairingCode();
    });

    draw();
    attempt(refresh).then(() => settings.phoneAddress ? renew() : undefined);
    const timer = setInterval(() => attempt(refresh), OFTEN);
    dialog.addEventListener("close", () => {
        clearInterval(timer);
        dialog.remove();
    });
    document.body.append(dialog);
    dialog.showModal();
    dialog.focus();
}

/** @param {{link: string, qr: string[] | null}} code */
function codeOf({link, qr}) {
    const typed = new URL(link).hash.replace("#pair=", "");
    if (!qr) return html`<a class="link web" href=${link}>${link}</a>`;
    const size = qr.length + 2 * MARGIN;
    const path = qr.flatMap((row, y) => [...row].map((m, x) => m === "1" ? `M${x + MARGIN} ${y + MARGIN}h1v1h-1z` : "")).join("");
    return html`<svg viewBox="0 0 ${size} ${size}" role="img" aria-label="QR code" shape-rendering="crispEdges">${svg`<path d=${path} />`}</svg>
        <span class="typed" title=${link}>${typed}</span>`;
}
