// Where windows open, and how to open others, drawn into the real app. Usage: node mock-default.mjs WEB OUT [SEGOE FONT]
import {existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync} from "node:fs";
import {tmpdir} from "node:os";
const [, , web, out, segoe] = process.argv;
const {openWindow, startServer, fakeSSH} = await import(`${web}/e2e/harness.js`);
mkdirSync(out, {recursive: true});
const icons = segoe && existsSync(segoe) ? `@font-face{font-family:"Segoe Fluent Icons";src:url(data:font/ttf;base64,${readFileSync(segoe).toString("base64")})}` : "";
const css = `${icons} :root{--ui:Inter!important;--chrome-font:13px/20px Inter!important}
.opened{position:fixed;z-index:9;box-sizing:border-box;padding:4px;border:1px solid var(--stroke,#0002);border-radius:8px;background:light-dark(#fbfbfb,#2c2c2c);box-shadow:0 8px 16px #0003;font:13px/20px Inter;color:var(--text)}
.opened p{margin:0;padding:6px 12px 4px;font-size:12px;color:var(--text-2)} .opened div{padding:6px 12px;border-radius:4px;display:flex;justify-content:space-between;gap:16px} .opened div.on{background:light-dark(#0000000f,#ffffff14);box-shadow:inset 3px 0 0 -0px var(--accent)} .opened small{color:var(--text-2);font-size:12px}`;
const env = {SHELL: "/bin/bash", HOME: mkdtempSync(`${tmpdir()}/home-`)};
const shortcuts = [{name: "console", folder: "~/src/console"}];
const {bin} = fakeSSH();
const shot = async (page, name, height, width = 700) => {
    await page.waitForTimeout(300);
    const c = await page.context().newCDPSession(page);
    const {data} = await c.send("Page.captureScreenshot", {clip: {x: 0, y: 0, width, height, scale: 2}});
    writeFileSync(`${out}/${name}.png`, Buffer.from(data, "base64"));
};
const item = (t, k = "") => t ? `<div class="item" role="menuitem"><span class="text">${t}</span>${k ? `<span class="key">${k}</span>` : ""}</div>` : `<div class="line"></div>`;
const first = item("New tab", "Ctrl+T") + item("New window", "Ctrl+N") + item();
const make = async (url) => {
    const w = await openWindow(url, "windows"), {page} = w;
    await page.addStyleTag({content: css});
    await w.run("mkdir -p ~/src/console && cd ~/src/console"); await w.run("clear");
    await page.setViewportSize({width: 700, height: 460});
    return page;
};
const menu = async (page, h) => {
    await page.locator(".new:visible").first().click({button: "right"});
    await page.waitForTimeout(300);
    await page.evaluate((h) => { document.querySelector("rag-menu:popover-open").innerHTML = h; }, h);
};
const powershell = (page) => page.evaluate(() => {
    const all = document.createTreeWalker(document.querySelector("rag-tabbar"), NodeFilter.SHOW_TEXT);
    while (all.nextNode()) all.currentNode.data = all.currentNode.data.replace("bash", "pwsh");
});
const here = await startServer({env, settings: {shortcuts}});
const wsl = await startServer({bin, env, args: ["-ssh", "Debian"]});
await Promise.all([
    (async () => {
        const page = await make(here.url);
        await menu(page, first + item("New tab with Git Bash") + item() + item("New window on Debian") + item() + item("console"));
        await powershell(page);
        await shot(page, "1", 300);
        await page.keyboard.press("Escape");
        await page.locator("rag-navbar .star").click();
        await page.waitForTimeout(400);
        await page.evaluate(() => {
            const fly = [...document.querySelectorAll("dialog,[popover]")].find((e) => e.querySelector("[name=run]"));
            const label = [...fly.querySelectorAll("label")].at(-1);
            label.insertAdjacentHTML("afterend", `<label style="display:flex;gap:8px;align-items:center"><input type="checkbox" checked style="margin:0"><span>New windows open here</span></label>`);
            fly.querySelector("[name=shell] option").textContent = "Default (pwsh)";
        });
        await powershell(page);
        await shot(page, "3", 400);
    })(),
    (async () => {
        const page = await make(wsl.url);
        await menu(page, first + item("New tab with bash") + item("New tab with zsh") + item() + item("New window on Windows"));
        await shot(page, "2", 270);
    })(),
    (async () => {
        const first = (await openWindow(here.url, "windows")).page;
        const page = await first.context().newPage();
        await page.goto(here.url);
        await page.goto(`${new URL("/?settings", page.url())}`);
        await page.addStyleTag({content: css});
        await page.setViewportSize({width: 700, height: 460});
        await page.getByText("Shell", {exact: true}).first().click();
        await page.waitForTimeout(300);
        await page.evaluate(() => {
            const say = (name, text) => { [...document.querySelector(`[name=${name}]`).closest("label").childNodes].find((n) => n.nodeType === 3 && n.data.trim()).data = text; };
            say("host", "New windows open");
            say("shell", "Preferred shell");
            document.querySelector("[name=host]").innerHTML = "<option>PowerShell</option>";
            document.querySelector("[name=shell]").innerHTML = "<option>fish</option>";
        });
        await shot(page, "4", 300);
        await page.locator("[name=host]").click();
        await page.waitForTimeout(400);
        await page.evaluate(() => {
            const menu = document.querySelector("rag-menu:popover-open");
            const row = (t, on) => `<div class="item" role="menuitemradio" aria-checked="${Boolean(on)}"><span class="text">${t}</span></div>`;
            const line = `<div class="line"></div>`;
            menu.innerHTML = row("PowerShell", true) + row("Git Bash") + line + row("Debian") + row("devbox") + line + row("console");
        });
        await shot(page, "5", 420);
    })(),
]);
process.exit(0);
