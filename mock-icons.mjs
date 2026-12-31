// Icons for programs in tabs and the sidebar, drawn into the real app. Usage: node mock-icons.mjs WEB OUT ICONS [SEGOE FONT]
// ICONS is the icons folder of the npm package simple-icons.
import {existsSync, mkdirSync, readFileSync, writeFileSync} from "node:fs";
const [, , web, out, icons, segoe] = process.argv;
const {openWindow, startServer} = await import(`${web}/e2e/harness.js`);
mkdirSync(out, {recursive: true});
const font = segoe && existsSync(segoe) ? `@font-face{font-family:"Segoe Fluent Icons";src:url(data:font/ttf;base64,${readFileSync(segoe).toString("base64")})}` : "";
const hex = {claude: "#D97757", vim: "#019733", nodedotjs: "#5FA04E", python: "#3776AB", postgresql: "#4169E1", docker: "#6172FF"};
const css = `${font}
.prog{display:block;width:16px;height:16px;flex:none} .prog svg{display:block;width:100%;height:100%;fill:currentColor}
.brand .prog{color:var(--c)} .busy .prog{width:11px;height:11px}
.around{position:relative;display:grid;place-items:center;width:20px;height:20px;margin:-2px} .around .ring{position:absolute;inset:0;width:20px;height:20px} .around .ring circle{stroke-width:1.4}
rag-tabs .tab .state:has(.prog,.symbol-host){display:flex!important;margin-left:0} rag-tabs .tab .state:has(.prog,.symbol-host)+.label{margin-left:0!important}`;
const prog = (n) => `<span class="prog" style="--c:${hex[n]}">${readFileSync(`${icons}/${n}.svg`, "utf8").replace(/<title>.*?<\/title>/, "")}</span>`;
const sym = (n) => `<span class="symbol symbol-${n}"></span>`;
const ring = `<svg class="ring" viewBox="0 0 16 16" width="16" height="16"><circle cx="8" cy="8" r="6.5"/></svg>`;
/** What a place has: a program's icon, one of ours, or none of its own. */
const icon = (kind, state, was, now) => {
    const one = now && !now.startsWith("=") ? prog(now) : sym(now ? now.slice(1) : was);
    if (kind === "now") return state === "busy" ? ring : sym(was);
    return state === "busy" ? now ? `<span class="around">${ring}${one}</span>` : ring : one;
};
const tabs = [["console - bash", "", "console", ""], ["vim notes.md", "", "console", "vim"], ["npm run dev", "busy", "console", "nodedotjs"], ["make test", "busy", "console", ""], ["ssh prod", "", "console", "=host"]];
const rows = [["Fix the cache", "~/src/console · Detached", "busy", "agent", "claude"], ["Review the parser", "~/src/console · Detached", "asking", "agent", "claude"], ["python3", "~/data · Detached", "", "console", "python"], ["psql orders", "~/src/shop · Open elsewhere", "", "console", "postgresql"], ["docker compose up", "~/src/shop · Detached", "busy", "console", "docker"], ["tail -F app.log", "/var/log · Detached", "busy", "console", ""]];
const {url} = await startServer({env: {SHELL: "/bin/bash"}, settings: {experiments: ["layout"]}});
await Promise.all([["windows", "light"], ["gnome", "dark"]].map(async ([p, scheme]) => {
    const w = await openWindow(url, p), {page} = w;
    await page.emulateMedia({colorScheme: scheme}); await page.addStyleTag({content: css}); await page.setViewportSize({width: 1060, height: 370});
    await w.run("mkdir -p ~/src/console && cd ~/src/console"); await w.run("clear"); await w.run("date +%A");
    for (let i = 1; i < tabs.length; i++) { await page.keyboard.press("Control+t"); await w.shows(i + 1); await w.idle(); }
    await page.keyboard.press("Alt+1").catch(() => {}); await page.locator("rag-tabs .tab").first().click(); await w.shows(1);
    if (!await page.locator("rag-sessions.docked").count()) await page.locator(".sessions:visible").first().click();
    await page.waitForTimeout(700);
    for (const kind of ["now", "one", "brand"]) {
        await page.evaluate(([kind, tabs, rows]) => {
            document.body.classList.toggle("brand", kind === "brand");
            [...document.querySelectorAll("rag-tabs .tab")].forEach((t, i) => { const [label, state, h] = tabs[i]; t.querySelector(".label").textContent = label; const s = t.querySelector(".state"); s.className = `state ${state}`; s.innerHTML = h; });
            document.querySelector("rag-sessions [role=listbox]").innerHTML = rows.map(([text, under, state, h]) => `<div class="choice" role="option"><span class="icon state ${state}">${h}</span><span class="text">${text}<span class="under">${under}</span></span></div>`).join("");
        }, [kind, tabs.map(([l, s, was, now]) => [l, s, icon(kind, s, was, now)]), rows.map(([t, u, s, was, now]) => [t, u, s, icon(kind, s, was, now)])]);
        await page.waitForTimeout(150);
        const c = await page.context().newCDPSession(page);
        const {data} = await c.send("Page.captureScreenshot", {clip: {x: 0, y: 0, width: 1060, height: 370, scale: 2}});
        writeFileSync(`${out}/${p}-${kind}.png`, Buffer.from(data, "base64"));
    }
}));
process.exit(0);
