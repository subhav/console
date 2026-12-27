import {test} from "node:test"; import {mkdirSync, writeFileSync} from "node:fs"; import {startApp, openWindow} from "./e2e/harness.js";
// A shell shared with an agent, drawn into the real app: what says so. See README.md.
const D = "mockups/"; mkdirSync(D, {recursive: true});
const spark = `<svg class="spark" viewBox="0 0 16 16" width="14" height="14" fill="currentColor"><path d="M8 1c.6 4.2 2.8 6.4 7 7-4.2.6-6.4 2.8-7 7-.6-4.2-2.800-6.400-7-7 4.200-.6 6.400-2.800 7-7z"/></svg>`;
const CSS = `
.shared-note { position: absolute; right: 10px; top: 50%; translate: 0 -50%; display: flex; align-items: center; gap: 6px; font: 12px var(--ui); color: var(--muted); }
.shared-note b { font-weight: 400; font-size: 14px; padding: 0 3px; } .spark { flex: none; } .shared-note .spark { width: 11px; height: 11px; }
.cell.current { position: relative; } .command .gutter .spark { width: 11px; height: 11px; }
.tinted { --agent: light-dark(#7a4fb5, #c3a2ee); }
.tinted .tab.shared .state, .tinted .shared-note, .tinted .by-agent > .cell.input > .gutter { color: var(--agent); }
.tinted .tab.shared { box-shadow: inset 0 -2px var(--agent) !important; }
.tinted .cell.current { background: color-mix(in srgb, var(--agent) 9%, transparent) !important; }`;
const scenes = [["marks", false, "light"], ["color", true, "light"], ["color-dark", true, "dark"]];
test("x", async () => { const {url} = await startApp();
 for (const [name, tinted, scheme] of scenes) {
  const w = await openWindow(url, "gnome"); const {page} = w; await page.emulateMedia({colorScheme: scheme}); await page.setViewportSize({width: 720, height: 400});
  const run = async (c) => { await page.keyboard.type(c); await page.keyboard.press("Enter"); await page.waitForTimeout(450); };
  await run(String.raw`rm -f config.toml; printf 'timeout = 0\n' > config.toml; printf 'test:\n\t@grep -q "timeout = 5" config.toml || { echo "test_connect: timed out after 0 s" >&2; exit 1; }\n\t@echo 14 passed\n' > Makefile; git init -q . 2>/dev/null; git add -A; clear`);
  await run("export DATABASE_URL=postgres:///dev"); await run("make test"); await run("cat config.toml"); await run("sed -i 's/= 0/= 5/' config.toml && make test"); await run("echo $DATABASE_URL");
  await page.getByRole("button", {name: "New tab"}).click(); await page.waitForTimeout(900); await page.locator("rag-tabs .tab").first().click(); await page.waitForTimeout(300);
  await page.addStyleTag({content: CSS});
  await page.evaluate(([spark, tinted]) => { document.documentElement.classList.toggle("tinted", tinted);
   const tab = document.querySelector("rag-tabs .tab"); tab.classList.add("shared"); tab.querySelector(".state").innerHTML = spark;
   const front = document.querySelector(".tab-page:not(.behind)"); const cs = [...front.querySelectorAll(".command")].slice(-5);
   for (const c of cs.slice(2, 4)) { c.classList.add("by-agent"); c.querySelector(".cell.input > .gutter").innerHTML = spark; }
   const p = front.querySelector(".cell.current"); p.insertAdjacentHTML("beforeend", `<span class="shared-note">${spark}Shared with an agent<b>×</b></span>`); }, [spark, tinted]);
  const cdp = await page.context().newCDPSession(page); await cdp.send("Emulation.setDeviceMetricsOverride", {width: 720, height: 400, deviceScaleFactor: 2, mobile: false}); await page.mouse.move(400, 380); await page.waitForTimeout(500);
  await page.screenshot({path: `${D}agent-shared-${name}.png`}); }
});
