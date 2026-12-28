// Films sessions going between a sidebar and tabs, and between two tab bars, a picture
// for each frame (f0000.jpg on, 60 a second) in OUT, for ffmpeg. The consoles are real,
// in frames; the rest is drawn, and moves by itself: see story. PICK=10,427 draws only
// those frames. With TOTAL (count.json has it) and PART=0/4 to 3/4, four can share it.
import {startServer, openWindow, tempDir, playwright} from "./e2e/harness.js"; import {test} from "node:test"; import {createServer} from "node:http"; import {readFileSync, linkSync, writeFileSync} from "node:fs";
import {mkdirSync} from "node:fs";
const OUT = process.env.OUT ?? "mockups", [part, of] = (process.env.PART ?? "0/1").split("/").map(Number), PICK = process.env.PICK?.split(",").map(Number);
mkdirSync(OUT, {recursive: true});
const launch = playwright.chromium.launch.bind(playwright.chromium);
playwright.chromium.launch = async (...a) => { const b = await launch({args: ["--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebSockets"]}), make = b.newContext.bind(b); b.newContext = (o) => make({...o, viewport: {width: 1280, height: 800}, deviceScaleFactor: 1.5}); return b; };
const icon = (n) => "data:image/svg+xml;base64," + readFileSync(`static/icons/${n}.svg`, "base64");
const ICONS = Object.fromEntries(["sessions", "search", "more", "new-tab", "close", "chevron", "console", "agent", "host"].map((n) => [n, icon(n)]));
const CSS = `* { box-sizing: border-box } html, body { height: 100% } body { margin: 0; overflow: hidden; background: radial-gradient(circle at 78% 75%, #4d86ea, #a5c5ec 38%, #c6dbef); font: 14px/20px Inter, "Segoe UI", sans-serif; color: #1b1b1b; --accent: #2b7cd3; --t2: #5d6066; --ln: rgb(0 0 0 / 9%) }
 #win { position: absolute; left: 80px; top: 46px; width: 1120px; height: 700px; border-radius: 8px; overflow: hidden; background: linear-gradient(100deg, #e9f0f8, #e6eaf4); box-shadow: 0 0 0 1px rgb(0 0 0 / 14%), 0 14px 44px rgb(0 0 0 / 28%) } #win > * { position: absolute }
 .s { display: inline-block; width: 16px; height: 16px; background: currentColor; mask: center / contain no-repeat } .s.sm { width: 12px; height: 12px } ${Object.entries(ICONS).map(([n, u]) => `.s-${n} { mask-image: url(${u}) }`).join("")}
 .tool { width: 34px; height: 32px; border-radius: 4px; display: grid; place-items: center } #sessions { left: 8px; top: 6px; background: rgb(0 0 0 / 5%) }
 #addr { left: 272px; top: 5px; right: 226px; height: 33px; border-radius: 4px; background: #fbfcfe; border: 1px solid rgb(0 0 0 / 7%); border-bottom-color: rgb(0 0 0 / 42%); padding: 6px 10px 0 34px } #addr .s { position: absolute; left: 10px; top: 8px } #addr .s.sm { left: auto; right: 11px; top: 10px }
 #head { left: 18px; top: 54px; font-size: 12px; color: var(--t2) }
 .pane { background: #fff; border: 1px solid var(--ln); border-width: 1px 0 0 1px; border-radius: 8px 0 0 0; background-clip: padding-box; overflow: hidden } .pane > * { position: absolute; left: 0; top: 0; height: 100%; border: 0 }
 .c { z-index: 5; left: 0; top: 0 } .c > * { position: absolute } .c .bg { inset: 0; border-radius: 6px } .c .fly { inset: 0; border-radius: 6px; background: #f8fafd; box-shadow: 0 0 0 1px rgb(0 0 0 / 8%), 0 8px 20px rgb(0 0 0 / 18%) }
 .c .tab { inset: 0; background: #fff; border: 1px solid var(--ln); border-bottom: 0; border-radius: 8px 8px 0 0; background-clip: padding-box } .c .feet { left: -4px; right: -4px; bottom: 0; height: 5px; background: radial-gradient(circle at 0 0, transparent 4px, #fff 4.6px) 0 0 / 5px 5px, radial-gradient(circle at 100% 0, transparent 4px, #fff 4.6px) 100% 0 / 5px 5px; background-repeat: no-repeat }
 .c .ic { left: 11px; top: 8px; width: 16px; height: 16px; color: #454a52 } .c .ic i { position: absolute; right: -3px; top: -3px; width: 7px; height: 7px; border-radius: 50% } .c .t { left: 38px; top: 6px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis } .c .d { left: 38px; right: 8px; top: 25px; font-size: 12px; line-height: 16px; color: var(--t2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis } .c .w { right: 10px; top: 6px; font-size: 12px; color: var(--t2) } .c .x { right: 11px; top: 8px; line-height: 0 } .c .sep { right: 0; top: 8px; bottom: 8px; width: 1px; background: rgb(0 0 0 / 10%) }
 #drop { z-index: 8; border-radius: 6px; background: rgb(43 124 211 / 13%); border: 1.5px solid rgb(43 124 211 / 55%) } .plus { z-index: 4 } #cur { position: absolute; z-index: 99; left: 0; top: 0 }
 .agent { background: #fff; padding: 22px 28px; font-size: 14px; line-height: 21px; overflow: hidden } .agent > div { max-width: 640px; margin: 0 auto } .agent .q { background: #f1f3f6; border-radius: 10px; padding: 9px 14px; margin: 0 0 16px auto; width: fit-content; max-width: 85% } .agent p { margin: 0 0 12px } .agent code { font: 13px "DejaVu Sans Mono", monospace; background: #f1f3f6; border-radius: 4px; padding: 1px 5px } .agent .st { color: var(--t2); font-size: 13px; margin-bottom: 12px } .agent .ask { border: 1px solid #e0b060; background: #fffaf0; border-radius: 8px; padding: 12px 14px; margin-top: 16px } .agent b { font-weight: 600 } .agent .bt { display: flex; gap: 8px; margin-top: 10px } .agent .bt span { border: 1px solid rgb(0 0 0 / 14%); border-radius: 4px; padding: 4px 14px; background: #fff } .agent .bt span:first-child { background: var(--accent); color: #fff }`;
const AGENT = `<div><div class="q">Cached entries never expire. Can you find out why, and fix it?</div><p>The expiry was being compared in seconds, but it's stored in milliseconds, so nothing was ever old enough to remove.</p><p>I changed <code>expired()</code> in <code>cache.go</code> to compare the times themselves, and added a test that fails without the fix.</p><div class="st">Edited 2 files, ran 3 commands</div><p>All tests pass. It's committed on <code>fix-expiry</code>.</p><div class="ask"><b>Wants to run a command</b><br><code>git push origin fix-expiry</code><div class="bt"><span>Allow</span><span>Don't allow</span></div></div></div>`;
const setup = (AGENT) => {
  const $ = (s) => document.querySelector(s), sym = (n, c = "") => `<span class="s s-${n} ${c}"></span>`, clamp = (v, a = 0, b = 1) => Math.max(a, Math.min(b, v)), mix = (a, b, k) => a + (b - a) * k;
  const P = {cache: ["console", "cache", "", "", "", "~/project/cache"], logs: ["console", "logs", "", "", "", "~/project/logs"], fix: ["agent", "Fix cache expiry", "Wants to run git push origin fix-expiry", "2m", "asking", "~/project/cache"], npm: ["console", "npm run dev", "cache/web", "3h", "busy", ""], flags: ["agent", "Rename the flags", "Editing cmd/main.go", "6m", "busy", ""], test: ["console", "go test ./...", "Exit status 1, in store", "20m", "failed", "~/project/store"], release: ["console", "make release", "releases", "41m", "busy", ""], notes: ["console", "notes", "", "", "", ""]};
  const M = {list: ["fix", "npm", "flags", "test", "release", "notes"], g: [["cache", "logs"], []], front: ["cache", null], focus: 0};
  const L = 264, W = 1120, TOP = 84; let split = {v: 0, d: 0}, wantSplit = 0, drop = {v: 0, d: 0}, zone = "", drag = null, press = 0, ptr = {x: 640, y: 420}, n = 0;
  document.body.innerHTML = `<div id="win"><span class="tool" id="sessions">${sym("sessions")}</span><div id="head">Not in this window</div><div id="addr">${sym("host")}<span id="path"></span>${sym("chevron", "sm")}</div><span class="tool" style="right:182px;top:6px">${sym("search")}</span><span class="tool" style="right:142px;top:6px">${sym("more")}</span>${["M0 5h10", "M.5 1.5a1 1 0 0 1 1-1h7a1 1 0 0 1 1 1v7a1 1 0 0 1-1 1h-7a1 1 0 0 1-1-1z", "M0 0l10 10M10 0L0 10"].map((p, i) => `<svg style="right:${110 - i * 46}px;top:17px" width="10" height="10" fill="none" stroke="#1b1b1b"><path d="${p}"/></svg>`).join("")}<div class="pane" id="p0"></div><div class="pane" id="p1"></div><span class="tool plus" id="n0">${sym("new-tab", "sm")}</span><span class="tool plus" id="n1">${sym("new-tab", "sm")}</span><div id="drop"></div></div><svg id="cur" width="24" height="32" viewBox="-1 -1 22 30"><path d="M0 0v23l5.5-5 4 9 4-1.7-3.9-8.7h7.4z" fill="#fff" stroke="#000" stroke-width="1.3"/></svg>`;
  const chips = {}, body = {};
  for (const id in P) { const [i, t, d, w, s] = P[id]; const e = document.createElement("div"); e.className = "c"; const dot = {asking: "#c77700", failed: "#c42b1c"}[s];
    e.innerHTML = `<div class="tab"></div><div class="feet"></div><div class="fly"></div><span class="ic">${s === "busy" ? `<svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="#2b7cd3" stroke-width="1.6" stroke-linecap="round"><circle class="ring" cx="8" cy="8" r="6.4" stroke-dasharray="11 40"/></svg>` : sym(i)}${dot ? `<i style="background:${dot}"></i>` : ""}</span><span class="t">${t}</span><span class="d" style="${s === "asking" ? "color:#8a5000" : ""}">${d}</span><span class="w">${w}</span><span class="x">${sym("close", "sm")}</span><span class="sep"></span>`;
    $("#win").append(e); chips[id] = {e, q: (c) => e.querySelector(c), x: null, z: 0, quiet: !d}; }
  window.regBody = (id, el) => { body[id] = el; };
  { const a = document.createElement("div"); a.className = "agent"; a.innerHTML = AGENT; body.fix = a; $("#p0").append(a); }
  const where = (id) => M.list.includes(id) ? "list" : M.g[0].includes(id) ? 0 : M.g[1].includes(id) ? 1 : null;
  const take = (id) => { M.list = M.list.filter((i) => i !== id); M.g = M.g.map((g) => g.filter((i) => i !== id)); };
  const rect = (g) => { const w = W - L, a = w * (1 - .5 * split.v); return g ? [L + a + 3 * split.v, w - a - 3 * split.v] : [L, a - 3 * split.v]; };
  const tabW = (g) => Math.min(210, (rect(g)[1] - 52) / Math.max(1, M.g[g].length));
  const target = (id) => { const at = where(id); if (at === "list") { let y = 78; for (const i of M.list) { if (i === id) break; y += chips[i].quiet ? 34 : 50; } return [8, y, 248, chips[id].quiet ? 32 : 48, 0]; }
    if (at === null) return null; const w = tabW(at); return [rect(at)[0] + 8 + w * M.g[at].indexOf(id), 50, w, 34, 1]; };
  const refront = (id) => M.g.forEach((g, i) => { if (M.front[i] === id && !g.includes(id) && g.length) M.front[i] = g[g.length - 1]; });
  const hover = () => { const {id} = drag, {x, y} = ptr; let z = "", i = 0;
    if (x < L) z = "list"; else if (y < TOP + 8) z = wantSplit && x > rect(1)[0] ? 1 : 0; else if (!wantSplit && x > L + (W - L) * .55) z = "split";
    if (z === "list") { let top = 78; for (const r of M.list.filter((r) => r !== id)) { const h = chips[r].quiet ? 34 : 50; if (y > top + h / 2) i++; top += h; } } else if (z === 0 || z === 1) i = clamp(Math.round((x - drag.dx + 0 - rect(z)[0] - 8) / tabW(z)), 0, M.g[z].filter((r) => r !== id).length);
    zone = z; take(id); if (z === "list") M.list.splice(i, 0, id); else if (z === 0 || z === 1) M.g[z].splice(i, 0, id); refront(id); };
  const end = () => { const {id} = drag; drag = null; if (zone === "split") { M.g[1] = [id]; wantSplit = 1; zone = 1; } if (zone === 0 || zone === 1) { M.front[zone] = id; M.focus = zone; }
    zone = ""; if (wantSplit && !M.g[1].length) { wantSplit = 0; M.focus = 0; } };
  const spring = (o, k, to, w = 21) => { const dt = 1 / 60, v = o["v" + k] ?? 0, x = o[k] - to, t = (v + w * x) * dt, e = Math.exp(-w * dt); o[k] = to + (x + t) * e; o["v" + k] = (v - w * t) * e; if (Math.abs(o[k] - to) < .002 && Math.abs(o["v" + k]) < .02) { o[k] = to; o["v" + k] = 0; } };
  const draw = () => { n++; spring(split, "v", wantSplit, 17); spring(drop, "v", drag && zone === "split" ? 1 : 0, 26);
    for (const id in chips) { const c = chips[id], held = drag?.id === id && drag.moved; const T = target(id) ?? [0, 0, 210, 34, 1];
      if (c.x === null) [c.x, c.y, c.w, c.h, c.k, c.lift] = [...T, 0];
      if (held) { c.x = ptr.x - Math.min(drag.dx, c.w - 20); c.y = ptr.y - Math.min(drag.dy, c.h - 8); c.vx = c.vy = 0; if (T[4] === 1) T[2] = Math.max(T[2], 150); } else { spring(c, "x", T[0]); spring(c, "y", T[1]); }
      spring(c, "w", T[2]); spring(c, "h", T[3]); spring(c, "k", T[4]); const far = !held && Math.abs(c.y - T[1]) > 24 && (c.vk || c.moving); c.moving = far; spring(c, "lift", held || far ? 1 : 0, 30);
      const g = where(id), front = (g === 0 || g === 1) && M.front[g] === id && !held, k = clamp(c.k), q = c.q, focus = front && g === M.focus;
      Object.assign(c.e.style, {transform: `translate(${c.x}px,${c.y}px)`, width: `${c.w}px`, height: `${c.h}px`, zIndex: held ? 30 : c.lift > .05 ? 20 : front ? 7 : 5});
      const settled = front ? clamp(1 - c.lift) * clamp((k - .8) * 5) : 0; q(".tab").style.opacity = q(".feet").style.opacity = settled; q(".fly").style.opacity = c.lift;
      q(".t").style.cssText = `right:${mix(P[id][3] ? 40 : 8, 30, k)}px;font-size:${mix(14, 12.5, k)}px;font-weight:${focus ? 600 : 400};color:${(g === "list" && c.quiet) || (k > .5 && !focus && !held) ? "#5d6066" : "#1b1b1b"}`;
      q(".d").style.opacity = clamp(1 - k * 2.5); q(".w").style.opacity = clamp(1 - k * 2.5); q(".x").style.opacity = clamp((k - .6) * 2.5) * (front || held ? 1 : .75);
      const gg = g === 0 || g === 1 ? M.g[g] : [], at = gg.indexOf(id); q(".sep").style.opacity = k > .95 && !front && !held && gg[at + 1] && M.front[g] !== gg[at + 1] ? 1 : 0;
      q(".ring")?.setAttribute("transform", `rotate(${Math.floor(n / 4) * 24} 8 8)`); }
    for (const g of [0, 1]) { const [x, w] = rect(g), p = $("#p" + g); Object.assign(p.style, {left: `${x}px`, top: `${TOP - 1}px`, width: `${Math.max(0, w)}px`, height: `${701 - TOP}px`, visibility: g && split.v < .003 ? "hidden" : ""});
      const plus = $("#n" + g), px = x + 8 + tabW(g) * M.g[g].length + 6; plus.style.visibility = g && split.v < .6 ? "hidden" : ""; const o = plus.o ??= {x: px}; if (g && split.v < 1) { o.x = px; o.vx = 0; } spring(o, "x", px); Object.assign(plus.style, {transform: `translate(${o.x}px,51px)`, left: 0, top: 0}); }
    for (const id in body) { const g = M.front.indexOf(id), b = body[id]; b.style.display = "block"; b.style.visibility = g < 0 || (g && split.v < .003) ? "hidden" : "";
      if (g >= 0) { const [x, w] = rect(g), v = Math.max(g ? 420 : 0, w - 1); b.style.position = "absolute"; b.style.width = `${v}px`; b.style.left = 0; if (b.at !== g) { b.at = g; if (b.isAgent || b.tagName !== "IFRAME") $("#p" + g).append(b); else b.pane = g; } } }
    for (const id in body) if (body[id].tagName === "IFRAME") { const b = body[id], g = M.front.indexOf(id); if (g >= 0) { const [x, w] = rect(g); Object.assign(b.style, {zIndex: 3, left: `${x + 1}px`, top: `${TOP}px`, height: `${700 - TOP}px`, clipPath: `inset(0 ${Math.max(0, parseFloat(b.style.width) - (w - 1))}px 0 0 round 7px 0 0 0)`}); } }
    { const w = (W - L) / 2; Object.assign($("#drop").style, {left: `${L + w + 6 + (1 - drop.v) * 24}px`, top: `${TOP + 6}px`, width: `${w - 12 - (1 - drop.v) * 24}px`, height: `${700 - TOP - 12}px`, opacity: drop.v}); }
    $("#path").textContent = P[M.front[M.focus]][5]; $("#cur").style.transform = `translate(${80 + ptr.x}px,${46 + ptr.y}px) scale(${1 - .1 * press})`; };
  const ease = (x) => x < .5 ? 4 * x ** 3 : 1 - (-2 * x + 2) ** 3 / 2;
  const mid = (id, fx = .45) => { const [x, y, w, h] = target(id); return [x + w * fx, y + Math.min(h, 34) / 2]; };
  function* wait(s) { for (let i = 0; i < s * 60; i++) yield; }
  function* move(s, to, bend = 0) { const [x, y] = to, a = {...ptr}, m = Math.round(s * 60); for (let i = 1; i <= m; i++) { const e = ease(i / m); ptr = {x: mix(a.x, x, e), y: mix(a.y, y, e) + Math.sin(Math.PI * e) * bend}; if (drag) { if (Math.hypot(ptr.x - a.x, ptr.y - a.y) > 4) drag.moved = true; if (drag.moved) hover(); } yield; } }
  function* click(id) { yield* move(.6, mid(id)); yield* wait(.12); press = 1; yield* wait(.08); press = 0; if (where(id) === "list") { take(id); M.g[M.focus].push(id); } const g = where(id); M.front[g] = id; M.focus = g; yield* wait(.05); }
  function* grab(id, fx) { yield* move(.6, mid(id, fx)); yield* wait(.12); press = 1; const c = chips[id]; drag = {id, dx: ptr.x - c.x, dy: ptr.y - c.y, moved: false}; yield* wait(.12); }
  function* let_() { yield* wait(.14); press = 0; end(); yield* wait(.05); }
  window.marks = {}; const mark = (k) => window.marks[k] = n;
  function* story() { yield* wait(.5); yield* click("fix"); mark("click"); yield* wait(1);
    yield* grab("logs"); yield* move(.9, [120, 270], 30); mark("tolist"); yield* let_(); yield* wait(.8);
    yield* grab("test"); yield* move(1.1, [900, 380]); mark("half"); yield* wait(.45); yield* let_(); mark("split"); yield* wait(1.1);
    yield* grab("cache"); yield* move(1.1, [952, 68], 40); mark("across"); yield* let_(); yield* wait(1.1);
    yield* grab("test"); yield* move(1, [130, 235], 50); yield* let_(); yield* wait(.8);
    yield* grab("cache"); yield* move(1, [380, 68], 50); mark("back"); yield* let_(); yield* wait(1.4); }
  const run = story(); window.step = () => { const {done} = run.next(); draw(); return {done, sig: JSON.stringify([M, zone, press, ptr, split.v, drop.v, Object.values(chips).map((c) => [c.x, c.y, c.w, c.h, c.k, c.lift].map((v) => Math.round(v * 50))), Math.floor(n / 4)])}; }; draw();
};
test("film", async () => {
  const cmds = {cache: ["mkdir -p cache && cd cache && touch cache.go cache_test.go", "clear", "ls", "printf 'ok  \\texample/cache\\t0.004s\\nok  \\texample/cache/web\\t0.012s\\n'"],
    test: [`mkdir -p store && cd store; go() { printf -- '--- FAIL: TestReopen (0.02s)\\n    store_test.go:41: got 2 entries, want 3\\nFAIL\\nFAIL\\texample/store\\t0.031s\\nok  \\texample/store/disk\\t0.108s\\n'; return 1; }`, "clear", "go test ./..."]};
  const srv = {}; for (const id in cmds) srv[id] = (await startServer()).url;
  const w0 = await openWindow(srv.cache, "windows"), {page} = w0; await page.context().addInitScript(() => { try { window.chrome ??= {}; window.chrome.webview ??= {postMessage() {}}; } catch {} });
  const http = createServer((q, r) => { r.setHeader("content-type", "text/html"); r.end(`<!doctype html><style>${CSS}</style>`); }); await new Promise((r) => http.listen(0, "127.0.0.1", r)); const port = String(http.address().port); await page.goto(`http://127.0.0.1:${port}/`); await page.evaluate(setup, AGENT);
  await page.route((u) => u.port !== port && u.pathname === "/", async (r) => { if (r.request().resourceType() !== "document") return r.fallback(); const a = await r.fetch({maxRedirects: 0}), headers = a.headers(); delete headers["x-frame-options"]; delete headers["content-security-policy"]; await r.fulfill({response: a, headers}); });
  for (const id in cmds) { const at = new URL(srv[id]); const h = new URLSearchParams(at.hash.slice(1)); h.delete("app"); h.delete("gtk"); at.hash = String(h);
    await page.evaluate(({id, src}) => { const f = document.createElement("iframe"); f.src = src; f.id = "f-" + id; f.style.cssText = "position:absolute;width:855px;height:616px;left:0;top:0;border:0;z-index:50"; document.querySelector("#win").append(f); }, {id, src: at.href});
    const f = await (await page.$("#f-" + id)).contentFrame(); await f.waitForSelector(".current .cm-content").catch(async (e) => { console.log("rror:", f.url(), await f.evaluate(() => document.body.innerText.slice(0, 300))); await page.screenshot({path: `${OUT}/bad.png`}); throw e; }); await f.addStyleTag({content: `rag-tabs, rag-nav { display: none !important } html, body { background: #fff !important } body { padding: 0 !important } body > main { border: 0 !important; border-radius: 0 !important }`});
    for (const c of cmds[id]) { await f.click(".current .cm-content"); await page.keyboard.type(c); await page.keyboard.press("Enter"); await page.waitForTimeout(450); } }
  await page.evaluate(() => { for (const id of ["cache", "test"]) regBody(id, document.querySelector("#f-" + id)); document.activeElement?.blur(); });
  const from = part, shots = []; let last = "", prev = null;
  const total = Number(process.env.TOTAL ?? 0), a = total ? Math.floor(total * part / of) : 0, b = total ? Math.floor(total * (part + 1) / of) : 1e9;
  for (let i = 0; ; i++) { const {done, sig} = await page.evaluate(() => step()); const mine = PICK ? PICK.includes(i) : i >= a && i < b;
    if (mine && !process.env.COUNT) { const file = `${OUT}/f${String(i).padStart(4, "0")}.jpg`; if (sig === last && prev && !PICK) linkSync(prev, file); else { await page.waitForTimeout(PICK ? 120 : 0); await page.screenshot({path: file, quality: 92, type: "jpeg"}); prev = file; } }
    last = sig; if (done || i >= b) { if (done) writeFileSync(`${OUT}/count.json`, JSON.stringify({n: i + 1, marks: await page.evaluate(() => marks)})); break; } }
  await page.close(); http.close();
});
