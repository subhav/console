// An overview of the agents, beside whichever tab is in front: what waits for
// one, what works, what has changed, and where to start another. Drawn over
// claude/acp. Copy to its web/ and run with node --test.
import {startServer, openWindow} from "./e2e/harness.js";
import {execFileSync} from "node:child_process";
import {mkdirSync, writeFileSync} from "node:fs";
import {test} from "node:test";
import {fileURLToPath} from "node:url";

const out = process.env.OUT ?? "mockups";
mkdirSync(out, {recursive: true});
const WIDTH = 1100, HEIGHT = 760, PANEL = 316;

const section = (title, body, more = "") => `<section><h3>${title}<span>${more}</span></h3>${body}</section>`;
const files = (list) => list.map(([f, a, b]) => `<button class="line"><code>${f}</code><i class="plus">+${a}</i><i class="minus">−${b}</i></button>`).join("");
const recent = (list) => list.map(([t, when]) => `<button class="line"><span>${t}</span><time>${when}</time></button>`).join("");
const working = (t, what, time) => `<button class="agent"><b class="spin"></b><span>${t}<small>${what}</small></span><time>${time}</time></button>`;
const waits = (t, who, ask, answers) => `<div class="waits"><button class="line"><span>${t}</span><time>${who}</time></button>${ask}<div class="does">${answers.map((a, i) => `<button class="${i === answers.length - 1 && answers.usual ? "usual" : ""}">${a}</button>`).join("")}</div></div>`;
const start = `<div class="start"><span>What should it do?</span><div><button>Claude ▾</button><button>~/project</button></div></div>`;
const PAST = [["Why the janitor leaks", "yesterday"], ["Move the CLI to flag sets", "Tuesday"], ["Speed up TestJanitor", "last week"]];

const scenes = {
    idle: {tabs: [], html: start
        + section("Changes", files([["main.go", 1, 1]]), "+1 −1")
        + section("Recent", recent([["Fix expired cache entries", "2h ago"], ...PAST]))},
    one: {tabs: [["Fix expired cache entries", "Claude", "works"]], html: start
        + section("Working", working("Fix expired cache entries", "Step 3 of 5: Make Len and Set agree with it", "2m"))
        + section("Changes", files([["cache/cache.go", 9, 2], ["cache/cache_test.go", 31, 14], ["main.go", 1, 1]]), "+41 −17")
        + section("Recent", recent(PAST))},
    several: {badge: 2, tabs: [["Fix expired cache entries", "Claude", "asks"], ["Update the docs", "Codex", "asks"], ["Flaky TestJanitor", "Claude", "works"]], html: start
        + section("Waiting for you",
            waits("Fix expired cache entries", "Claude", `<p>Run <code>git push origin fix-expiry</code></p>`, Object.assign(["Deny", "Always Allow", "Allow"], {usual: true}))
            + waits("Update the docs", "Codex", `<p>Should the page on expiry keep its old heading? Two others link to it.</p>`, ["Keep it", "Rename, and fix the links"]))
        + section("Working", working("Flaky TestJanitor", "go test -race -count=50 ./cache", "6m"))
        + section("Changes", files([["cache/cache.go", 24, 7], ["cache/janitor.go", 6, 1], ["cache/cache_test.go", 58, 41], ["docs/expiry.md", 19, 23], ["main.go", 1, 1]]), "+108 −73")
        + section("Recent", recent(PAST.slice(0, 2)))},
};

const CSS = `
.tab-page { margin-right: ${PANEL}px; }
#overview {
  position: fixed; right: 0; bottom: 0; width: ${PANEL}px; border-left: 1px solid var(--border); background: var(--bg); color: var(--fg); font: 13px/1.5 var(--ui); overflow: hidden; z-index: 6;
  & * { box-sizing: border-box; } & button { font: inherit; color: inherit; background: none; border: 0; padding: 0; text-align: start; }
  & header { display: flex; align-items: center; height: 46px; padding: 0 12px; background: var(--bar); font-weight: 700; font-size: 14.5px; & span { flex: 1; text-align: center; padding-left: 20px; } & svg { width: 16px; } }
  & code { font: 12px/1.6 var(--mono); } & time { color: var(--muted); font-size: 12px; white-space: nowrap; }
  & .start { margin: 12px 12px 4px; padding: 8px 10px 6px; border: 1px solid var(--border); border-radius: 8px; color: var(--muted); font-size: 14px;
    & > div { display: flex; gap: 12px; margin-top: 14px; font-size: 12px; color: var(--dim-fg); } }
  & section { padding: 10px 14px 11px; & + section { border-top: 1px solid var(--border); } }
  & h3 { display: flex; font: inherit; font-weight: 600; margin: 0 0 4px; & span { margin-left: auto; font-weight: 400; font-size: 12px; color: var(--muted); } }
  & .line { display: flex; gap: 6px; align-items: baseline; width: 100%; padding: 2px 0; & > :first-child { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } & i { font-style: normal; font-size: 12px; } }
  & .plus { color: var(--ok); } & .minus { color: var(--err-fg); }
  & .agent { display: flex; gap: 8px; width: 100%; padding: 2px 0; align-items: baseline; & > span { flex: 1; min-width: 0; } & small { display: block; font-size: 12px; color: var(--dim-fg); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } }
  & .spin { width: 11px; height: 11px; border-radius: 50%; border: 1.6px solid var(--border); border-top-color: var(--accent); flex: none; translate: 0 1px; }
  & .waits { margin: 4px -6px 0; padding: 5px 10px 9px; border: 1px solid var(--border); border-radius: 8px; background: var(--prompting); & + .waits { margin-top: 8px; }
    & p { margin: 1px 0 7px; color: var(--fg); & code { overflow-wrap: anywhere; } } & .line > :first-child { font-weight: 600; } }
  & .does { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; & button { padding: 2px 11px; border: 1px solid var(--stroke, var(--border)); border-radius: var(--radius, 6px); background: var(--surface, var(--bg)); &.usual { background: var(--accent); border-color: transparent; color: #fff; } } }
}
.tool.overview { position: relative; background: var(--button-hover); & svg { width: 16px; height: 16px; } & em { position: absolute; top: 2px; right: 1px; min-width: 14px; height: 14px; border-radius: 7px; background: #e5a50a; color: #000; font: 700 10px/14px var(--ui); text-align: center; } }`;

test("mockups", async () => {
    const {url, dir} = await startServer({args: ["-agent", `${process.execPath} ${fileURLToPath(new URL("e2e/fake-agent.js", import.meta.url))}`]});
    const git = (...args) => execFileSync("git", ["-c", "user.name=me", "-c", "user.email=me@example.com", ...args], {cwd: dir});
    const main = (port) => writeFileSync(`${dir}/main.go`, `package main\n\nfunc main() {\n\tserve(":${port}")\n}\n`);
    git("init", "-q");
    main(80);
    git("add", ".");
    for (const message of ["cache: a janitor, once a minute", "serve: a status page"]) git("commit", "-q", "--allow-empty", "-m", message);
    main(8080);
    const w = await openWindow(url, "gnome");
    const {page} = w;
    await page.setViewportSize({width: WIDTH, height: HEIGHT});
    await page.addStyleTag({content: CSS});
    for (const cmd of ["git log --oneline", "git diff"]) await w.run(cmd);
    const cdp = await page.context().newCDPSession(page);
    let open = 0;
    for (const [name, {tabs, html, badge = 0}] of Object.entries(scenes)) {
        for (; open < tabs.length; open++) {
            await w.menu("New agent tab");
            await page.locator("rag-agent").nth(open).getByLabel("Mode").waitFor({state: "attached"});
        }
        await page.evaluate((tabs) => {
            const did = {is: "did", call: {toolCallId: "x", kind: "execute", title: "x"}, output: ""};
            [...document.querySelectorAll("rag-agent")].forEach(({agent}, i) => {
                const [title, name, is] = tabs[i];
                Object.assign(agent, {title, name, state: "working", turns: [{text: "x", about: null, over: false, version: 1, began: Date.now(), parts: is === "asks" ? [{...did, options: []}] : []}]});
                agent.changed();
            });
        }, tabs);
        if (tabs.length) await page.locator("rag-tabs .tab").first().click();
        await page.evaluate(({html, badge}) => {
            document.querySelector("#overview")?.remove();
            document.querySelector(".tool.overview")?.remove();
            const el = document.createElement("aside");
            el.id = "overview";
            el.innerHTML = `<header><span>Agents</span><svg viewBox="0 0 16 16"><path d="M4 4l8 8M12 4l-8 8" stroke="currentColor" stroke-width="1.8"/></svg></header>${html}`;
            document.body.append(el);
            const place = () => el.style.top = `${document.querySelector(".tab-page:not(.behind)").getBoundingClientRect().top}px`;
            place();
            setTimeout(place, 200);
            const button = document.createElement("button");
            button.className = "tool overview";
            button.innerHTML = `<svg viewBox="0 0 16 16"><path d="M3 2.5h10a1 1 0 0 1 1 1v7a1 1 0 0 1-1 1H8l-3 3v-3H3a1 1 0 0 1-1-1v-7a1 1 0 0 1 1-1z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/></svg>${badge ? `<em>${badge}</em>` : ""}`;
            document.querySelector("rag-nav .tool.search").before(button);
        }, {html, badge});
        await page.mouse.move(300, 700);
        await page.waitForTimeout(600);
        const shot = await cdp.send("Page.captureScreenshot", {format: "png", clip: {x: 0, y: 0, width: WIDTH, height: HEIGHT, scale: 2}});
        writeFileSync(`${out}/agent-overview-${name}.png`, Buffer.from(shot.data, "base64"));
    }
    await page.close();
});
