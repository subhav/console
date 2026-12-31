// Shortcuts, recent folders and a host's color, drawn into the real app. Usage: node mock-shortcuts.mjs WEB OUT [SEGOE FONT]
import {existsSync, mkdirSync, readFileSync, writeFileSync} from "node:fs";
const [, , web, out, segoe] = process.argv;
const {openWindow, startServer, fakeSSH} = await import(`${web}/e2e/harness.js`);
mkdirSync(out, {recursive: true});
const icons = segoe && existsSync(segoe) ? `@font-face{font-family:"Segoe Fluent Icons";src:url(data:font/ttf;base64,${readFileSync(segoe).toString("base64")})}` : "";
const path = "M8 1.6l1.95 4.1 4.45.6-3.25 3.1.8 4.45L8 11.7l-3.95 2.15.8-4.45L1.6 6.3l4.45-.6z";
const css = `${icons} :root{--red:light-dark(#b3262b,#ff8a80)}
.star{border:0;background:none;color:var(--text-2);width:26px;display:inline-flex;align-items:center;justify-content:center;padding:0;align-self:stretch} .star.on{color:var(--accent)}
.offered .choice .star{width:16px;align-self:center;margin:-4px 0}
.offered{max-height:none!important}
.offered .choice.s .text{flex:none;min-width:76px} .offered .choice.s .detail{flex:1 1 auto} .offered .choice .does{color:var(--text-2)} .detail b{font-weight:400;color:var(--red)} .text b{font-weight:400;color:var(--red)}
.fly{position:fixed;z-index:9;width:300px;box-sizing:border-box;padding:14px 16px;border:1px solid var(--stroke);border-radius:var(--float-radius);background:var(--menu);color:var(--text);box-shadow:var(--float-shadow);font:var(--body)}
.fly h3{margin:0 0 10px;font:var(--strong)} .fly label{display:grid;grid-template-columns:74px 1fr;align-items:center;margin-bottom:8px;color:var(--text-2)}
.fly i{font-style:normal;color:var(--text);box-shadow:inset 0 0 0 1px var(--border);border-radius:var(--radius);padding:4px 8px;background:var(--field);min-height:20px;white-space:nowrap;overflow:hidden} .fly i.f{outline:2px solid var(--accent);outline-offset:-1px} .fly i.n{box-shadow:none;background:none;padding-left:0} .fly i.p{color:var(--text-2)} .fly u{text-decoration:none;background:Highlight;color:HighlightText}
.fly .b{display:flex;gap:8px;justify-content:flex-end;margin-top:14px} .fly b{font-weight:400;box-shadow:inset 0 0 0 1px var(--border);border-radius:var(--radius);padding:4px 16px;background:var(--field)} .fly b.pri{background:var(--accent);box-shadow:none;color:light-dark(#fff,#000)}
.sw{display:flex;gap:9px} .sw s{width:16px;height:16px;border-radius:50%;box-sizing:border-box;border:1px solid var(--border)} .sw s.at{outline:2px solid var(--text);outline-offset:2px}
.prod .host{background:color-mix(in srgb,var(--red) 16%,transparent)!important;color:var(--red)!important;border-radius:var(--radius)}`;
const {bin} = fakeSSH();
const servers = await Promise.all(["devbox", "prod"].map((h) => startServer({bin, args: ["-ssh", h], env: {SHELL: "/bin/bash"}})));
await Promise.all([["windows", "light"], ["gnome", "dark"]].map(async ([p, scheme]) => {
    const windows = p === "windows", cap = (s) => windows ? s : s.replace(/ (tab|window|with)/g, (m, w) => w === "with" ? m : ` ${w[0].toUpperCase()}${w.slice(1)}`);
    const star = (on) => `<span class="star ${on ? "on" : ""}">${windows && icons ? `<span style="font:14px 'Segoe Fluent Icons'">${on ? "\uE735" : "\uE734"}</span>` : `<svg width="15" height="15" viewBox="0 0 16 16" fill="${on ? "currentColor" : "none"}" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="${path}"/></svg>`}</span>`;
    const make = async (i, dir) => {
        const w = await openWindow(servers[i].url, p), {page} = w;
        await page.emulateMedia({colorScheme: scheme}); await page.addStyleTag({content: css});
        await w.run(`mkdir -p ${dir} && cd ${dir}`); if (!i) await w.run("git init -q ."); await w.run("clear"); await w.run("date +%A");
        await page.setViewportSize({width: 700, height: 460}); await page.waitForTimeout(300);
        return page;
    };
    const heights = [320, 330, 440, 380, 290, 225];
    const shoot = async (page, n) => { await page.waitForTimeout(250); const c = await page.context().newCDPSession(page); const {data} = await c.send("Page.captureScreenshot", {clip: {x: 0, y: 0, width: 700, height: heights[n - 1], scale: 2}}); writeFileSync(`${out}/${p}-${n}.png`, Buffer.from(data, "base64")); };
    const row = (name, at, does = "", {on = false, s = true, extra = ""} = {}) => `<div class="choice ${s ? "s" : ""}" aria-selected="${on}"><span class="text">${name}</span>${at ? `<span class="detail">${at}</span>` : ""}${does ? `<span class="does">${does}</span>` : ""}${extra}</div>`;
    const folder = (name, o = {}) => row(name, "", o.does ?? "", {...o, s: false}), group = (t) => `<div class="group">${t}</div>`;
    const list = async (page, h) => { await page.evaluate((h) => { const nav = document.querySelector("rag-nav"); nav.querySelectorAll(".offered").forEach((o) => { o.style.display = "none"; }); const o = document.createElement("div"); o.className = "offered"; o.innerHTML = h; nav.querySelector(".address").append(o); }, h); };
    const setStar = (page, on) => page.evaluate((h) => { document.querySelector(".address > .star")?.remove(); document.querySelector("rag-nav .chevron").insertAdjacentHTML("beforebegin", h); }, star(on));
    const box = (page, at, right, h) => page.evaluate(([at, right, h]) => { const r = document.querySelector(at).getBoundingClientRect(); const f = document.createElement("div"); f.className = "fly"; f.style.top = `${r.bottom + 6}px`; f.style.left = `${right ? Math.min(r.right - 300, innerWidth - 308) : r.left}px`; f.innerHTML = h; document.body.append(f); }, [at, right, h]);
    const page = await make(0, "~/Projects/console");
    const input = page.getByRole("combobox", {name: "Address"});
    await setStar(page, true);
    await box(page, ".address > .star", true, `<h3>Shortcut added</h3><label>Name<i class="f"><u>console</u></i></label><label>Address<i class="n">devbox:~/Projects/console</i></label><label>Shell<i>Default (bash)</i></label><label>Run first<i class="p">Nothing</i></label><div class="b"><b>Remove</b><b class="pri">Done</b></div>`);
    await shoot(page, 1); await page.evaluate(() => document.querySelector(".fly").remove());
    await page.evaluate(() => document.querySelector("rag-nav").edit("path"));
    await list(page, group("Shortcuts") + row("console", "~/Projects/console") + row("logs", "/var/log · tail -F app.log", "new tab") + group("Recent folders") + folder("~/Projects/console/web/src") + folder("~/Projects/web_shell", {on: true, extra: star(false)}) + folder("/etc/nginx") + folder("~/Downloads")); await shoot(page, 2);
    await page.evaluate(() => document.querySelector("rag-nav").edit("host"));
    await list(page, group("Shortcuts") + row("console", "~/Projects/console") + row("logs", "/var/log · tail -F app.log", "new tab") + row("app", "<b>prod</b>:/srv/app", "new window") + group("Recent folders") + folder("~/Projects/web_shell") + folder("<b>prod</b>:/etc/nginx", {does: "new window"}) + group("Connect to") + folder("<b>prod</b>", {does: "new window"}) + folder("staging", {does: "new window"})); await shoot(page, 3);
    await input.fill("ap"); await page.waitForTimeout(400);
    await list(page, group("Shortcuts") + row("app", "<b>prod</b>:/srv/app", "new window", {on: true}) + group("Recent folders") + folder("~/Projects/api-gateway") + folder("/usr/share/applications") + group("Go to folder on devbox") + folder("apps")+ group("Connect to") + folder("ap", {does: "new window"})); await shoot(page, 4);
    await page.keyboard.press("Escape"); await page.keyboard.press("Escape"); await page.evaluate(() => document.querySelectorAll(".offered").forEach((o) => o.remove())); await page.waitForTimeout(200);
    await page.locator(".new:visible").first().click({button: "right"}); await page.waitForTimeout(300);
    const item = (t, k = "") => `<div class="item" role="menuitem"><span class="text">${t}</span>${k ? `<span class="key">${k}</span>` : ""}</div>`, line = `<div class="line"></div>`;
    await page.evaluate((h) => { document.querySelector("rag-menu:popover-open").innerHTML = h; }, item(cap("New tab"), "Ctrl+T") + item(cap("New window"), "Ctrl+N") + line + item("console") + item("logs") + line + item(cap("New tab with zsh")) + item(cap("New tab with fish"))); await shoot(page, 5); await page.close();
    const prod = await make(1, "/tmp/srv-app"); await setStar(prod, true); await prod.evaluate(() => { document.querySelector(".address").classList.add("prod"); });
    await box(prod, ".address .host", false, `<h3>prod</h3><label>Color<span class="sw">${["transparent", "#d13438", "#ca5010", "#c19c00", "#107c10", "#0078d4", "#8764b8"].map((c, i) => `<s class="${i === 1 ? "at" : ""}" style="background:${c}"></s>`).join("")}</span></label><div class="b"><b class="pri">Done</b></div>`);
    await shoot(prod, 6); await prod.close();
}));
process.exit(0);
