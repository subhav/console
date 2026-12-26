import {startServer, openWindow} from "./e2e/harness.js";
import {test} from "node:test";
import {mkdirSync} from "node:fs";
// The settings dialog, drawn into the real app. See README.md.
const out = process.env.OUT ?? "mockups";
mkdirSync(out, {recursive: true});
const CSS = `
:root { --ui: Inter !important; --chrome-font: 13px/20px Inter !important; }
.gnome { --chrome-font: 14.67px/21px Inter !important; }
.settings { width: min(520px, 100vw - 40px); max-height: calc(100vh - 40px); padding: 0; display: flex; flex-direction: column; color: var(--text);
  & h1 { margin: 0; } & .scroll { overflow: auto; }
  & h2 { margin: 0 0 6px; font: inherit; font-weight: 600; } & .note { margin: -4px 0 8px; text-align: start; color: var(--text-2); font-size: .92em; }
  & .rows { margin: 0 0 20px; } & .row { display: flex; align-items: center; gap: 12px; } & .name { flex: 1; } & small { display: block; color: var(--text-2); font-size: .88em; line-height: 1.35; }
  & .value { display: flex; align-items: center; gap: 6px; color: var(--text); }
  & .switch { position: relative; border-radius: 99px; box-sizing: border-box; flex: none; & i { position: absolute; border-radius: 50%; } }
  & .file { color: var(--accent); text-decoration: none; } & .foot { color: var(--text-2); font-size: .92em; } }
.windows .settings { width: min(560px, 100vw - 40px); & .scroll { padding: 24px 24px 20px; } & h1 { margin-bottom: 16px; } & h2 { font-size: 14px; }
  & .rows { display: grid; gap: 3px; } & .row { min-height: 48px; box-sizing: border-box; padding: 6px 16px; border: 1px solid light-dark(rgb(0 0 0 / 6%), rgb(0 0 0 / 10%)); border-radius: 4px; background: light-dark(rgb(255 255 255 / 70%), rgb(255 255 255 / 5%)); }
  background: light-dark(#f3f3f3, #202020);
  & .box { min-width: 150px; height: 32px; padding: 0 10px; justify-content: space-between; border: 1px solid light-dark(rgb(0 0 0 / 6%), rgb(255 255 255 / 7%)); border-bottom-color: light-dark(rgb(0 0 0 / 16%), rgb(255 255 255 / 7%)); border-radius: 4px; background: light-dark(#fffc, #fff1); }
  & .switch { width: 40px; height: 20px; border: 1px solid light-dark(#0009, #fff9); & i { width: 12px; height: 12px; top: 3px; left: 3px; background: light-dark(#0009, #fffc); } &.on { background: var(--accent); border-color: var(--accent); & i { left: 23px; background: light-dark(#fff, #000); } } }
  & .buttons { margin: 0; } }
.gnome .settings { background: light-dark(#fafafb, #222226); & .scroll { padding: 6px 24px 24px; }
  & .head { position: relative; padding: 13px; text-align: center; & h1 { font-size: 1em; line-height: 21px; font-weight: 700; } & .x { position: absolute; right: 11px; top: 11px; width: 24px; height: 24px; border-radius: 50%; background: color-mix(in srgb, currentColor 10%, transparent); display: grid; place-items: center; font-size: 13px; } }
  & .rows { border-radius: 12px; background: light-dark(#fff, #36363a); box-shadow: 0 0 0 1px rgb(0 0 6 / 3%), 0 1px 3px 1px rgb(0 0 6 / 7%); } & .row { min-height: 50px; padding: 4px 12px; & + .row { border-top: 1px solid light-dark(rgb(0 0 6 / 8%), rgb(0 0 6 / 36%)); } } & h2 { font-weight: 700; }
  & .spin { display: flex; gap: 6px; align-items: center; & b { width: 30px; height: 30px; border-radius: 50%; display: grid; place-items: center; font-weight: 400; background: color-mix(in srgb, currentColor 10%, transparent); } & span { min-width: 26px; text-align: center; } }
  & .switch { width: 46px; height: 26px; background: color-mix(in srgb, currentColor 15%, transparent); & i { width: 20px; height: 20px; top: 3px; left: 3px; background: #fff; box-shadow: 0 2px 4px #0003; } &.on { background: var(--accent); & i { left: 23px; } } } }
.mac .settings { width: min(460px, 100vw - 40px); background: light-dark(#ececec, #2a2a2a); & .scroll { padding: 4px 20px 16px; }
  & .head { position: relative; padding: 11px; text-align: center; & h1 { font-size: 13px; line-height: 16px; font-weight: 600; } & .x { position: absolute; left: 12px; top: 12px; width: 13px; height: 13px; border-radius: 50%; background: #ff5f57; } }
  & .rows { border-radius: 6px; background: light-dark(rgb(0 0 0 / 3%), rgb(255 255 255 / 4%)); border: 1px solid light-dark(rgb(0 0 0 / 5%), rgb(255 255 255 / 6%)); } & .row { min-height: 36px; margin: 0 10px; & + .row { border-top: 1px solid light-dark(rgb(0 0 0 / 7%), rgb(255 255 255 / 8%)); } }
  & .box { height: 21px; padding: 0 4px 0 8px; border-radius: 5px; background: light-dark(#fff, #fff3); box-shadow: 0 0 0 .5px #0003, 0 1px 1px #0002; & .chev { background: var(--accent); color: #fff; border-radius: 4px; width: 15px; height: 15px; display: grid; place-items: center; } }
  & .switch { width: 26px; height: 15px; background: light-dark(#0002, #fff3); & i { width: 13px; height: 13px; top: 1px; left: 1px; background: #fff; box-shadow: 0 1px 1px #0004; } &.on { background: var(--accent); & i { left: 12px; } } } }`;
const chev = `<span class="chev"><svg width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.2"><path d="M2 3.5 5 6.5 8 3.5"/></svg></span>`;
/** @param {string} p */
function dialog(p) {
    const title = {windows: "Settings", gnome: "Preferences", mac: "Settings"}[p];
    const box = (/** @type {string} */ v) => p === "gnome" ? `<span class="value">${v} ${chev}</span>` : `<span class="value box">${v} ${chev}</span>`;
    const size = p === "gnome" ? `<span class="spin"><span>13</span><b>−</b><b>+</b></span>` : box("13");
    const row = (/** @type {string} */ name, /** @type {string} */ more, /** @type {string} */ control) => `<div class="row"><span class="name">${name}${more ? `<small>${more}</small>` : ""}</span>${control}</div>`;
    const on = (/** @type {boolean} */ v) => `<span class="switch${v ? " on" : ""}"><i></i></span>`;
    const T = (/** @type {string} */ s) => p === "mac" ? s.replace(/branch|change|environment|shell/g, (w) => w) : s;
    return `${p === "windows" ? "" : `<div class="head"><h1>${title}</h1><span class="x">${p === "gnome" ? "✕" : ""}</span></div>`}
        <div class="scroll">${p === "windows" ? `<h1>${title}</h1>` : ""}
        <h2>Text</h2><div class="rows">${row("Font", "", box("System monospace"))}${row("Size", "", size)}</div>
        <h2>Beside the prompt</h2><p class="note">Shown while there’s any</p>
        <div class="rows">${[["Git branch", true], ["Jujutsu change", false], ["Python environment", false], ["Conda environment", false], ["Nix shell", false], ["Container", false]].map(([n, v]) => row(T(String(n)), "", on(Boolean(v)))).join("")}</div>
        <span class="foot">These are kept in <a class="file">settings.json</a></span></div>
        ${p === "windows" ? `<form class="buttons"><button type="button">Close</button></form>` : ""}`;
}
test("settings", async () => {
    const {url} = await startServer();
    await Promise.all(["windows", "gnome", "mac"].flatMap((p) => (p === "windows" ? ["dark"] : ["light"]).map(async (scheme) => {
        const {page} = await openWindow(url, /** @type {any} */ (p));
        await page.emulateMedia({colorScheme: /** @type {any} */ (scheme)});
        await page.addStyleTag({content: CSS});
        await page.setViewportSize({width: 760, height: 640});
        const cdp = await page.context().newCDPSession(page);
        await cdp.send("Emulation.setDeviceMetricsOverride", {width: 760, height: 640, deviceScaleFactor: 2, mobile: false});
        await page.evaluate((html) => {
            const d = document.createElement("dialog");
            d.className = "dialog settings";
            d.innerHTML = html;
            document.body.append(d);
            d.showModal();
            /** @type {HTMLElement} */ (document.activeElement)?.blur();
        }, dialog(p));
        await page.waitForTimeout(500);
        await page.screenshot({path: `${out}/settings-${p}.png`});
    })));
});
