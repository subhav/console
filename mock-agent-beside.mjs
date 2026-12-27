import {startServer, openWindow} from "./e2e/harness.js"; import {test} from "node:test"; import {mkdirSync} from "node:fs"; import {fileURLToPath} from "node:url";
// An agent's tab and a shell's, side by side, drawn into the app of claude/acp. See README.md.
const D = "mockups/"; mkdirSync(D, {recursive: true}); const W = 1080, H = 560;
const CSS = `
main.pair { position: relative; } main.pair > .tab-page { content-visibility: visible !important; visibility: visible !important; z-index: 1 !important; right: 50% !important; width: auto !important; left: 0 !important; }
main.pair > .tab-page:has(rag-agent) { left: 50% !important; right: 0 !important; border-left: 1px solid var(--line); box-sizing: border-box; }
.joined { display: flex !important; padding: 0 !important; flex: 2 !important; } .joined > span { flex: 1; display: flex; justify-content: center; align-items: center; gap: 6px; min-width: 0; } .joined > i { width: 1px; height: 16px; align-self: center; background: color-mix(in srgb, var(--text) 25%, transparent); }
.joined > .on { font-weight: 600; } .joined > :not(.on) { color: var(--text-2); font-weight: 400; }
.sees { display: inline-flex; align-items: center; gap: 5px; padding: 1px 8px; border: 1px solid var(--border); border-radius: 6px; font: var(--small); color: var(--dim-fg); margin-bottom: 6px; } .sees .symbol { width: 13px; height: 13px; }
.mcode { position: relative; margin: 8px 0; border: 1px solid var(--border); border-radius: 6px; background: var(--bar); padding: 6px 10px; font: var(--mono-size)/1.45 var(--mono); } .mcode b { position: absolute; right: 5px; top: 4px; font: 400 12px/1.5 var(--ui); padding: 1px 8px; border: 1px solid var(--border); border-radius: 5px; background: var(--bg); color: var(--fg); }
.ghost { color: var(--fg); font: var(--mono-size)/1.45 var(--mono); }
.over { position: fixed; z-index: 20; left: 50%; translate: -50% 0; top: 60px; width: 620px; box-sizing: border-box; border: 1px solid var(--stroke); border-radius: 12px; background: var(--menu); color: var(--fg); box-shadow: 0 12px 40px rgb(0 0 0 / 28%); font: 13px/1.55 var(--ui); overflow: hidden; }
.over > div { padding: 12px 18px; } .over .q { font-size: 14px; border-bottom: 1px solid var(--border); display: flex; } .over .q b { margin-left: auto; font: 12px var(--ui); color: var(--muted); align-self: center; } .over p { margin: 0 0 8px; } .over .foot { display: flex; gap: 16px; padding: 8px 18px; border-top: 1px solid var(--border); color: var(--muted); font-size: 12px; } .over .foot span:last-child { margin-left: auto; }`;
const answer = `<p>Split it by what changes together. <code>server.go</code> does three jobs now: routes, the job queue, and reading the config.</p><p>I'd move the queue out first. Only two handlers use it, and it has its own tests already.</p>`;
const cmd = "git mv queue_test.go internal/queue/";
const code = (b) => `<div class="mcode">mkdir -p internal/queue &amp;&amp;<br>${cmd}<b>${b}</b></div>`;
test("x", async () => { const {url} = await startServer({args: ["-agent", `${process.execPath} ${fileURLToPath(new URL("e2e/fake-agent.js", import.meta.url))}`]});
 for (const scene of ["beside", "over"]) { const w = await openWindow(url, "gnome"); const {page} = w; await page.setViewportSize({width: W, height: H});
  const run = async (c) => { await page.keyboard.type(c); await page.keyboard.press("Enter"); await page.waitForTimeout(450); };
  await run("mkdir -p cmd internal; seq 412 > server.go; seq 96 > queue_test.go; seq 40 > config.go; git init -q . 2>/dev/null; clear"); await run("wc -l *.go"); await run("ls internal"); await run("git status --short");
  await page.addStyleTag({content: CSS});
  if (scene === "beside") {
   await w.menu("New agent tab"); const a = page.locator("rag-agent"); await a.getByLabel("Mode").waitFor(); const i = a.getByLabel("Ask the agent"); await i.fill("How would you split up the server?"); await i.press("Enter"); await page.waitForTimeout(1200);
   await page.evaluate(([html, cmd]) => { document.querySelector("main").classList.add("pair"); document.querySelector("rag-agent .turn .words").innerHTML = html;
    const [s, g] = document.querySelectorAll("rag-tabs .tab"); g.classList.add("joined"); const icon = (t) => t.querySelector(".symbol").outerHTML; g.innerHTML = `<span>${icon(s)}project - bash</span><i></i><span class="on">${icon(g)}How would you split up the server?</span>`; s.querySelector(".label").textContent = "logs - bash";
    const b = document.querySelector("rag-agent .cell.current .body"); b.style.flexWrap = "wrap"; b.insertAdjacentHTML("afterbegin", `<span class="sees" style="flex:none"><span class="symbol symbol-console"></span>Sees project - bash</span><span style="flex-basis:100%;height:0"></span>`);
    const p = document.querySelector("rag-console .cell.current .cm-line"); p.innerHTML = `mkdir -p internal/queue &amp;&amp;<br>${cmd}`; }, [answer + code("→ Shell") + "<p>Then give it a type of its own, so the handlers stop reaching into its fields.</p>", cmd]);
  } else await page.evaluate((html) => { const d = document.createElement("div"); d.className = "over"; d.innerHTML = html; document.body.append(d); }, `<div class="q">How would you split up the server?<b>~/project</b></div><div>${answer}${code("→ Shell")}</div><div class="foot"><span>Ask more…</span><span>Open beside &nbsp; ⌃⏎ &nbsp;&nbsp;&nbsp; Close &nbsp; Esc</span></div>`);
  const cdp = await page.context().newCDPSession(page); await cdp.send("Emulation.setDeviceMetricsOverride", {width: W, height: H, deviceScaleFactor: 2, mobile: false}); await page.waitForTimeout(500);
  await page.screenshot({path: `${D}agent-${scene}.png`}); }
});
