// Draws a list of sessions down the side of the window, in each platform's look:
// this window's tabs, then the host's other sessions. The list is only drawn.
import {startServer, openWindow, tempDir, playwright} from "./e2e/harness.js";
import {test, after} from "node:test";
import {mkdirSync, readFileSync, writeFileSync} from "node:fs";
import {join} from "node:path";
const out = "mockups"; mkdirSync(out, {recursive: true});
const launch = playwright.chromium.launch.bind(playwright.chromium);
playwright.chromium.launch = async (...a) => { const b = await launch(...a), make = b.newContext.bind(b); b.newContext = (o) => make({...o, deviceScaleFactor: 2}); return b; };
const A = "agent", C = "console";
// [icon, title, detail, when, state]
const DATA = {
  open: [[C, "cache", "", "", ""], [A, "Fix cache expiry", "Wants to run git push origin fix-expiry", "2m", "asking"], [C, "npm run dev", "cache/web", "3h", "busy"], [A, "Rename the flags", "Editing cmd/main.go", "6m", "busy"], [C, "logs", "", "", ""]],
  also: [[A, "Why is startup slow?", "Your turn", "25m", "done"], [C, "go test ./...", "Exit status 1, in cache", "20m", "failed"], [C, "make release", "releases", "41m", "busy"], [C, "notes", "", "", ""], [C, "~", "", "", ""]]};
const wall = (dark) => dark ? "radial-gradient(circle at 75% 70%, #1c3fa8, #10204f 45%, #0b1430)" : "radial-gradient(circle at 75% 70%, #2f6fe8, #8fb9ea 40%, #c3d9ee)";
const CSS = `
 .side .row.front { font-weight: 400 !important }
 .corner body > main { background-clip: padding-box !important; border-color: light-dark(rgb(0 0 0 / 9%), rgb(255 255 255 / 9%)) !important }
 .gnome .side.col { padding: 0 6px; background: var(--panel); border-right: 1px solid light-dark(rgb(0 0 6 / 7%), rgb(0 0 6 / 36%)) } .gnome .side .row { border-radius: 9px; padding: 7px 10px; margin-bottom: 2px } .gnome .side .row.front { background: var(--front) } .gnome .side .top { padding: 0 1px 0 10px } .gnome .side .top b { text-align: center; padding-left: 24px; font-weight: 700 } .gnome .side :is(.d,.w) { font-size: 9pt }
 .mac .side .row { padding: 5px 8px; column-gap: 8px; border-radius: 6px } .mac .side .t { line-height: 18px } .mac .side :is(.d,.w) { font-size: 11px; line-height: 14px } .mac .side .top b { visibility: hidden }
 .mac.mock-side.own rag-nav { padding-left: 10px } .mac .side .row > .ic { color: var(--symbol); margin-top: 1px }
 .mac:not(.glass) .side.col { background: color-mix(in srgb, #e3e6ec 92%, #7ab); border-right: 1px solid rgb(0 0 0 / 12%); padding: 0 10px } .mac:not(.glass) .side .row.front { background: rgb(0 0 0 / 11%); box-shadow: none }
 .mac.glass { --side: 272px } .mac.glass .side.col { inset: 8px auto 8px 8px; width: 256px; border: 0; border-radius: 18px; padding: 0 10px; background: linear-gradient(#f6f8fb, #f3f6fa); box-shadow: 0 0 0 1px rgb(0 0 0 / 5%), inset 0 0 0 1px #fff, 0 4px 18px rgb(0 0 0 / 9%) } .mac.glass .side .row { border-radius: 10px; padding: 6px 9px } .mac.glass .side .row.front { background: rgb(0 0 0 / 8%); box-shadow: none } .mac.glass .side .top { height: 44px; margin-right: -4px }
 .lights { position: fixed; z-index: 60; display: flex; gap: 8px } .lights i { width: 12px; height: 12px; border-radius: 50%; box-shadow: inset 0 0 0 .5px rgb(0 0 0 / 15%) } .glass .lights { gap: 9px } .glass .lights i { width: 14px; height: 14px }
 .side.pop .row { padding: 5px 10px } .side.pop .row.front { background: var(--hover-fill); box-shadow: none }
 .foldbtn { position: relative } .foldbtn::after { content: ""; position: absolute; right: 5px; top: 5px; width: 7px; height: 7px; border-radius: 50%; background: #c77700 }
 .corner rag-nav, .card rag-nav { background: none !important; border: 0 !important; box-shadow: none !important }
 .corner body > main { border: solid var(--line) !important; border-width: 1px 0 0 1px !important; border-radius: 8px 0 0 0; overflow: hidden }
 .card body > main { border: 1px solid var(--line) !important; border-radius: 8px; overflow: hidden; margin: 0 8px 8px 0 }
 .side .row.quiet:not(.front) { color: var(--text-2) }
 .mica .side.col { background: none; border: 0 } .mica .side .row.front { background: var(--sel); box-shadow: none } .mica .side .row.front::before { content: ""; position: absolute; left: 0; top: 50%; height: 16px; width: 3px; margin-top: -8px; border-radius: 2px; background: var(--accent) }
 .mica { --sel: light-dark(rgb(255 255 255 / 70%), rgb(255 255 255 / 6%)) } .mica body > .bg { position: fixed; z-index: -1; inset: 0; overflow: hidden; isolation: isolate } .bg > * { position: absolute; inset: 0 } .bg > .w { left: -120px; top: -80px; width: 1360px; height: 860px; background-size: 100% 100%; filter: blur(90px) } .bg > .l { mix-blend-mode: luminosity } .bg > .c { mix-blend-mode: color }
 .mica rag-nav { border-left: 1px solid var(--line) } .mica body > main { border-left: 1px solid var(--line) }
 :root { --side: 264px }
 .mock-side body { padding-left: var(--side) } .mock-side rag-tabs, .mock-side rag-nav :is(.sessions, .new) { display: none !important }
 .side { font: var(--chrome-font); color: var(--text); user-select: none }
 .side.col { position: fixed; z-index: 5; inset: 0 auto 0 0; width: var(--side); box-sizing: border-box; padding: 0 8px 8px; overflow: hidden; background: var(--title-bar, var(--chrome)); border-right: 1px solid var(--line) }
 .side .top { display: flex; align-items: center; height: var(--bar-height); gap: 2px; padding: 0 2px 0 8px } .side .top b { flex: 1; font-weight: 600 }
 .side h4 { margin: 14px 0 4px 10px; font: inherit; font-size: 12px; color: var(--text-2) }
 .side .row { position: relative; display: grid; grid-template-columns: 18px 1fr auto; column-gap: 10px; align-items: center; padding: 6px 10px; margin-bottom: 2px; border-radius: 6px }
 .side .row.front { background: var(--chrome); box-shadow: 0 0 0 1px var(--line); font-weight: 600 } .gnome .side .row.front { background: var(--press-fill); box-shadow: none }
 .side .row > .ic { position: relative; display: flex; justify-content: center; align-self: start; margin-top: 2px; color: var(--text-2) }
 .side .t, .side .d { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis } .side .d { grid-column: 2 / 4; font-size: 12px; line-height: 16px; color: var(--text-2); font-weight: 400 }
 .side .w { font-size: 12px; color: var(--text-2); font-weight: 400 }
 .side .asking .d { color: light-dark(#8a5000, #fcc419) }
 .side .row:is(.asking,.done,.failed) .ic::after { content: ""; position: absolute; right: -2px; top: -2px; width: 7px; height: 7px; border-radius: 50%; background: var(--accent) } .side .row.asking .ic::after { background: #c77700 } .side .row.failed .ic::after { background: #c42b1c }
 .side.pop { position: fixed; z-index: 50; left: 8px; top: 42px; width: 380px; padding: 6px; background: var(--menu); border: 1px solid var(--stroke); border-radius: 8px; box-shadow: var(--float-shadow) } .side.pop h4 { margin: 6px 0 4px 10px }
 .windows .symbol { display: inline-block !important; width: 16px !important; height: 16px !important; background: currentColor !important; mask: center / contain no-repeat !important } .windows .symbol::before { content: none !important }
 .windows :is(.symbol-close,.symbol-chevron,.symbol-new-tab) { width: 12px !important; height: 12px !important } ${["sessions","ports","search","more","new-tab","close","chevron","console","agent","host"].map((n) => `.windows .symbol-${n} { mask-image: url(static/icons/${n}.svg) !important }`).join(" ")}
 .wb { display: flex; align-self: stretch; margin: 0 -8px 0 6px } .wb span { width: 46px; display: grid; place-items: center } .windows rag-tabs .window-buttons { visibility: hidden }
 .wb.fixed { position: fixed; right: 8px; top: 0; height: 32px; z-index: 9 }`;
const side = ({data, front, cls, head, title}) => {
  document.querySelectorAll(".side, .wb").forEach((e) => e.remove());
  const col = cls === "col"; document.documentElement.classList.toggle("mock-side", col);
  const esc = (s) => s.replace(/&/g, "&amp;"); const sym = (n) => `<span class="symbol symbol-${n}"></span>`;
  const ring = `<svg class="ring" width="16" height="16" viewBox="0 0 16 16"><circle cx="8" cy="8" r="6.5"/></svg>`;
  const row = ([i, t, d, w, s], n, isFront) => `<div class="row ${s} ${isFront ? "front" : ""}"><span class="ic">${s === "busy" ? ring : sym(i)}</span><span class="t">${esc(t)}</span><span class="w">${isFront ? sym("close") : w}</span>${d ? `<span class="d">${esc(d)}</span>` : ""}</div>`;
  const el = document.createElement("div"); el.className = `side ${cls}`;
  el.innerHTML = (col ? `<div class="top"><b>${title}</b><button class="tool">${sym("new-tab")}</button></div>` + data.open.map((r, n) => row(r, n, n === front)).join("") : "") + `<h4>${head}</h4>` + data.also.map((r) => row(r)).join("");
  document.body.append(el);
  if (document.documentElement.classList.contains("windows")) { const wb = document.createElement("div"); wb.className = "wb" + (col ? "" : " fixed");
    wb.innerHTML = [`<path d="M0 5h10"/>`, `<rect x=".5" y=".5" width="9" height="9" rx="1"/>`, `<path d="M0 0l10 10M10 0L0 10"/>`].map((p) => `<span><svg width="10" height="10" fill="none" stroke="currentColor">${p}</svg></span>`).join("");
    (col ? document.querySelector("rag-nav") : document.body).append(wb); }
};

const buttons = `<span class="lights" style="LIGHTS"><i style="background:#ff5f57"></i><i style="background:#febc2e"></i><i style="background:#28c840"></i></span>`;
const SCENES = {
  "windows": {look: "windows", title: "", radius: 8}, "windows-dark": {look: "windows", title: "", radius: 8, dark: true},
  "gnome": {look: "gnome", title: "Sessions", radius: 15}, "gnome-dark": {look: "gnome", title: "Sessions", radius: 15, dark: true},
  "mac-26": {look: "mac", title: "", radius: 24, glass: true}, "mac-15": {look: "mac", title: "", radius: 10},
  "strip-and-list": {look: "gnome", title: "", radius: 15, strip: true},
};
for (const [name, {look, title, dark, glass, strip}] of Object.entries(SCENES)) test(name, async () => {
  mkdirSync(join(tempDir("home"), "cache"), {recursive: true});
  const {url} = await startServer(), w = await openWindow(url, look), {page} = w;
  await page.setViewportSize({width: 1120, height: strip ? 400 : 700});
  await page.emulateMedia({colorScheme: dark ? "dark" : "light"}); await page.addStyleTag({content: CSS});
  for (const c of ["mkdir -p cache/web && cd cache && touch cache.go cache_test.go", "clear", "ls", "printf 'ok  \\texample/cache\\t0.004s\\nok  \\texample/cache/web\\t0.012s\\n'", "git log --oneline -3 || echo 'warning: no repository yet' >&2"]) {
    await w.prompt.click(); await page.keyboard.type(c); await page.keyboard.press("Enter"); await page.waitForTimeout(400);
  }
  await page.evaluate(side, {data: DATA, front: 0, cls: strip ? "pop" : "col", head: "Not in this window", title});
  await page.evaluate(({look, glass, strip, wall, buttons, tint, over, open}) => {
    const root = document.documentElement.classList, $ = (s) => document.querySelector(s), add = (cls, html) => { const e = document.createElement("div"); e.className = cls; e.innerHTML = html; document.body.append(e); };
    document.querySelectorAll(".side .row").forEach((r) => r.classList.toggle("quiet", !r.querySelector(".d")));
    if (glass) root.add("glass");
    if (look === "windows") { root.add("mica", "corner"); add("bg", `<div class="w" style="background:${wall}"></div><div class="l" style="background:${tint}"></div><div class="c" style="background:${tint};opacity:${over}"></div>`); }
    if (look === "mac") add("", buttons.replace("LIGHTS", glass ? "left:25px;top:24px" : "left:20px;top:20px"));
    if (strip) { const tabs = open.map(([icon, label, description, , state]) => ({icon, label, description, state})), s = $("rag-tabs"); // as the app draws them, but it can't change them back
      for (const [k, v] of [["tabs", tabs], ["front", tabs[0]]]) Object.defineProperty(s, k, {get: () => v, set() {}}); s.requestUpdate(); $("rag-nav .sessions")?.style.setProperty("background", "var(--press-fill)"); }
    $("rag-nav input").value = "~/project/cache";
  }, {look, glass, strip, wall: wall(dark), buttons, tint: dark ? "#202020" : "#f3f3f3", over: dark ? .8 : .5, open: DATA.open});
  await page.waitForTimeout(500); await page.screenshot({path: `${out}/${name}.png`}); await page.close();
});
after(async () => { // each in its window's corners, on a desktop
  const b = await playwright.chromium.launch(), page = await b.newPage({viewport: {width: 1200, height: 800}});
  for (const [file, names, cols] of [["vertical-tabs", Object.keys(SCENES).slice(0, 6), 2], ["vertical-tabs-strip", ["strip-and-list"], 1]]) {
    await page.setContent(`<!doctype html><body style="margin:0;width:max-content;display:grid;grid-template-columns:repeat(${cols},auto)">` + names.map((n) => `<div style="padding:28px 36px 40px;background:${wall(SCENES[n].dark)}"><img style="display:block;width:${cols > 1 ? 720 : 900}px;border-radius:${SCENES[n].radius * (cols > 1 ? .643 : .8)}px;box-shadow:0 10px 36px #0006" src="data:image/png;base64,${readFileSync(`${out}/${n}.png`, "base64")}"></div>`).join(""));
    await page.waitForTimeout(300); await page.locator("body").screenshot({path: `${out}/${file}.png`});
  }
  await b.close();
});
