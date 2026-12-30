// Films the real page, a frame at a time: its animations are stepped, so that each frame is where it'd be.
import {test} from "node:test";
import {readFileSync} from "node:fs";
import {startServer, openWindow} from "./harness.js";
const OUT = process.env.OUT, FPS = 40;
test("film", async () => {
    const {url} = await startServer({settings: {experiments: ["layout"]}});
    const w = await openWindow(url, "windows"); const {page} = w;
    await page.setViewportSize({width: 1000, height: 560});
    const names = ["sessions","search","more","new-tab","close","chevron","console","host","file","output","variables"];
    const css = names.map((n) => `.windows .symbol.symbol-${n}{mask:url("data:image/svg+xml;base64,${readFileSync(`static/icons/${n}.svg`,"base64")}") center/contain no-repeat!important}`).join("") + `.windows .symbol{display:inline-block!important;width:16px!important;height:16px!important;background:currentColor!important}.windows .symbol::before{content:none!important}.windows .symbol:is(.symbol-close,.symbol-chevron,.symbol-new-tab){width:12px!important;height:12px!important}
      .windows .symbol:is(.symbol-minimize,.symbol-maximize,.symbol-restore,.symbol-close-window){width:10px!important;height:10px!important;background:none!important;border:1px solid;box-sizing:border-box}.windows .symbol.symbol-minimize{height:0!important;border-width:0 0 1px!important}.windows .symbol.symbol-close-window{border:0!important;background:linear-gradient(45deg,transparent 46%,currentColor 46% 54%,transparent 54%),linear-gradient(-45deg,transparent 46%,currentColor 46% 54%,transparent 54%)!important}
      #cur{position:fixed;left:0;top:0;z-index:2147483647;pointer-events:none;margin:0;padding:0;border:0;background:none;overflow:visible;inset:0 auto auto 0}`;
    await page.addStyleTag({content: css});
    const plus = () => page.locator("rag-tabs .new, rag-nav .new").filter({visible: true}).first().click();
    await w.run("mkdir -p ~/cache/web ~/logs ~/store ~/notes; cd ~/cache");
    const detach = async (setup, after) => { const n = await page.locator(".tab-page").count(); await plus(); await w.shows(n + 1); await w.idle(); await w.run(setup); if (after) await w.start(after); await page.waitForTimeout(400);
        await page.keyboard.press("Control+Shift+p"); await page.keyboard.type("Detach session"); await page.keyboard.press("Enter"); await page.waitForFunction((n) => document.querySelectorAll(".tab-page").length === n, n); };
    await detach("cd ~/notes"); await detach("cd ~/cache/web; npm() { sleep 1000; }", "npm run dev"); await detach("cd ~/store; ask() { read -p 'Deploy? '; }", "ask");
    await page.keyboard.type("clear"); await page.keyboard.press("Enter"); await w.run("ls"); await w.run("printf 'ok  \\texample/cache\\t0.004s\\nok  \\texample/cache/web\\t0.012s\\n'");
    await plus(); await w.shows(2); await w.idle(); await w.run("cd ~/logs; for i in 1 2 3 4 5; do echo \"05:0$i  GET /store/$i  200\"; done");
    await page.waitForTimeout(3500);
    await page.evaluate(() => {
        const c = document.createElement("div"); c.id = "cur"; c.popover = "manual"; c.innerHTML = `<svg width="20" height="28" viewBox="-1 -1 22 30"><path d="M0 0v23l5.5-5 4 9 4-1.7-3.9-8.7h7.4z" fill="#fff" stroke="#000" stroke-width="1.4"/></svg>`; document.body.append(c); c.showPopover();
        window.tick = (ms, x, y) => { c.style.translate = `${x}px ${y}px`; for (const a of document.getAnimations()) { if (a.playState === "finished") continue; a.pause(); const end = a.effect.getComputedTiming().endTime; const t = (a.currentTime ?? 0) + ms; if (t >= end) a.finish(); else a.currentTime = t; }
            return new Promise((d) => requestAnimationFrame(() => requestAnimationFrame(d))); };
    });
    let n = 0, x = 640, y = 380;
    const frame = async () => { await page.evaluate(([ms, x, y]) => tick(ms, x, y), [1000 / FPS, x, y]); await page.screenshot({path: `${OUT}/f${String(n++).padStart(4, "0")}.jpg`, type: "jpeg", quality: 92, animations: "allow"}); };
    const hold = async (s) => { for (let i = 0; i < s * FPS; i++) await frame(); };
    const go = async (s, tx, ty) => { const [fx, fy] = [x, y], m = Math.round(s * FPS); for (let i = 1; i <= m; i++) { const k = i / m, e = k < .5 ? 4 * k ** 3 : 1 - (-2 * k + 2) ** 3 / 2; x = fx + (tx - fx) * e; y = fy + (ty - fy) * e; await page.mouse.move(x, y); await frame(); } };
    const click = async () => { await page.mouse.down(); await frame(); await page.mouse.up(); };
    const mid = async (l, fx = .4) => { const b = await l.boundingBox(); return [b.x + b.width * fx, b.y + b.height / 2]; };
    const tab = (t) => page.locator("rag-tabs .tab", {hasText: t}), row = (t) => page.locator("#sessions .choice[id]:not(.held)", {hasText: t});
    const drag = async (l, tx, ty, s) => { await go(.45, ...await mid(l)); await page.mouse.down(); await go(s, tx, ty); await hold(.3); await page.mouse.up(); await hold(.6); };
    await hold(.4); await go(.55, 26, 22); await click(); await hold(.8); await click(); await hold(.6); await click(); await hold(.6);
    await drag(tab("logs"), 130, 215, .7);
    await go(.4, ...await mid(row("npm"))); await click(); await hold(.8);
    await drag(row("logs"), 860, 330, .8); await hold(.4);
    await go(.4, 999, 330);
    for (let i = 1; i <= 24; i++) { const width = Math.round(1000 - 300 * i / 24); await page.setViewportSize({width, height: 560}); x = width - 1; await frame(); }
    await hold(.5); await go(.5, 26, 22); await click(); await hold(1); await go(.35, 420, 420); await click(); await hold(.7);
    console.log("frames", n);
});
