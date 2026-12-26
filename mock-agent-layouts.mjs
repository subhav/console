// Three layouts of a conversation with an agent, with the same task done by
// Claude and by Codex, as it works and once it's done. All of it is drawn here,
// in the agent tab of claude/acp. Copy to its web/ and run with node --test.
import {startServer, openWindow} from "./e2e/harness.js";
import {mkdirSync, writeFileSync} from "node:fs";
import {test} from "node:test";
import {fileURLToPath} from "node:url";

const out = process.env.OUT ?? "mockups";
mkdirSync(out, {recursive: true});
const WIDTH = 1000, HEIGHT = 860;

const ASKED = "Why does Get return entries that have expired?";
const TASK = `Fix it, and check the rest of the package for the same mistake.

Set with a zero duration should mean "never expires". Don't change the exported API.`;
const c = (text) => `<code>${text}</code>`;

/** What each says, in the way it does. The steps are [kind, title, how it went, output]. */
const agents = {
    Claude: {
        first: `<p>${c("Get")} never looks at an entry's expiry. It finds the entry in the map and returns it, and only the janitor removes old ones, once a minute. So an entry can be returned for up to a minute after it has expired.</p>`,
        note: `<p>${c("Get")} is fixed. ${c("Len")} has the same problem, but which way is right depends on who uses it, so I'll ask.</p>`,
        steps: [["read", "Read cache/cache.go"], ["read", "Read cache/cache_test.go"], ["search", "Searched for “expires”"], ["edit", "cache/cache.go", "+9 −2"], ["run", "go test ./cache", "1.2s", "ok  \texample/cache\t0.412s"], ["search", "Searched for “cache.Len”"]],
        did: "Read 2 files, searched twice, edited 1, ran 1 command", time: "48s",
        now: null,
        ask: {blocks: true, text: "Should Len count entries that have expired, but haven't been removed yet?",
            options: [["No, only what Get would return", "The number on the server's status page goes down a little."], ["Yes, all that are in memory", "As it is now. I'd say so in its comment."]]},
        answer: `<p>Expired entries are never returned now, and the rest of the package agrees on what "expired" means.</p>
<ul><li><b>Get</b> treats an expired entry as missing, and removes it.</li><li><b>Set</b> with a zero duration keeps an entry for good. It used to expire at once.</li><li><b>Len</b> counts only what Get would return, as you chose.</li><li><b>Close</b> can be called twice. The second call used to panic, which I found on the way.</li></ul>
<p>The tests no longer sleep: they move the clock by hand.</p>
<table><tr><th>Test</th><th>What it covers</th></tr><tr><td>${c("TestDurations")}</td><td>Get and Set, before, at and after expiry</td></tr><tr><td>${c("TestLen")}</td><td>that expired entries aren't counted</td></tr><tr><td>${c("TestClose")}</td><td>closing twice, with ${c("-race")}</td></tr></table>
<p>The exported API is as it was. ${c("server")} shows ${c("Len")} on its status page, so that number may go down. Do you want a line about it in the changelog?</p>`,
        all: "Read 6 files, edited 3, ran 9 commands", total: "4m 12s",
    },
    Codex: {
        first: `<p>${c("Get")} reads the map without checking ${c("expires")} (${c("cache/cache.go:41")}). Expired entries stay visible until the janitor's next pass, at most 60 seconds later.</p>`,
        note: `<p>The fix is in place and the package's own tests pass. I'm running the whole suite with the race detector before I touch the janitor.</p>`,
        steps: [["read", "Read file 'cache/cache.go'"], ["search", "Search for 'expires' in cache"], ["read", "List files in 'cache'"], ["edit", "cache/cache.go", "+9 −2"], ["edit", "cache/cache_test.go", "+31 −14"], ["run", "go test ./cache", "1.1s", "ok  \texample/cache\t0.398s"]],
        did: "Read 2 files, searched once, edited 2, ran 1 command", time: "1m 26s",
        now: ["go test -race ./...", "38s", "ok  \texample/cache\t1.310s\nok  \texample/cli\t0.871s"],
        ask: {blocks: false, text: "Should Len leave out entries that have expired?",
            options: [["Leave them out", "Matches what Get returns."], ["Keep counting them", "No change for the status page."]]},
        answer: `<p>Fixed. Expired entries are no longer returned or counted, and the whole suite passes with ${c("-race")}.</p>
<h4>What changed</h4><ul><li>${c("cache/cache.go")}: Get checks expiry and removes what's expired. A zero duration means never.</li><li>${c("cache/janitor.go")}: Close is safe to call twice.</li><li>${c("cache/cache_test.go")}: a clock that tests move, instead of sleeping.</li></ul>
<h4>Worth knowing</h4><ul><li>${c("Len")} leaves out expired entries, so the server's status page may show a lower number.</li><li>I didn't change the exported API.</li></ul>`,
        all: "Read 5 files, edited 3, ran 7 commands", total: "3m 40s",
    },
};
const PLAN = [["done", "Fix Get"], ["done", "Look for the same mistake elsewhere"], ["now", "Make Len and Set agree with it"], ["", "Tests that don't sleep"], ["", "Run everything"]];
const FILES = {working: {Claude: [["cache/cache.go", 9, 2]], Codex: [["cache/cache.go", 9, 2], ["cache/cache_test.go", 31, 14]]}, done: [["cache/cache.go", 24, 7], ["cache/janitor.go", 6, 1], ["cache/cache_test.go", 58, 41]]};
const DIFF = [["same", "\te, ok := c.m[k]"], ["removed", "\treturn e.value, ok"], ["added", "\tif !ok || c.expired(e) {"], ["added", "\t\tdelete(c.m, k)"], ["added", "\t\treturn nil, false"], ["added", "\t}"], ["added", "\treturn e.value, true"]];

const LAST = [["edit", "cache/janitor.go", "+6 −1"], ["run", "go test ./cache", "1.2s"], ["run", "go test -race ./...", "1m 4s"]];

const chevron = `<svg class="ch" viewBox="0 0 16 16"><path d="M6 4l4 4-4 4"/></svg>`;
const plus = (a, b) => `<span class="plus">+${a}</span> <span class="minus">−${b}</span>`;
const ring = `<span class="spin"></span>`;
const plan = () => `<ul class="plan">${PLAN.map(([is, t]) => `<li class="${is}"><i>${is === "done" ? "✓" : ""}</i>${t}</li>`).join("")}</ul>`;
const files = (list) => list.map(([f, a, b]) => `<button class="file"><span>${f}</span>${plus(a, b)}</button>`).join("");
const sum = (list) => plus(list.reduce((n, f) => n + f[1], 0), list.reduce((n, f) => n + f[2], 0));
const ask = (name, {blocks, text, options}) => `<div class="ask"><p class="who">${blocks ? `${name} is waiting for you` : `${name} asks, and goes on meanwhile`}</p><p class="q">${text}</p>
    ${options.map(([a, b]) => `<button class="option"><span><b>${a}</b><small>${b}</small></span></button>`).join("")}</div>`;
const prompt = (name, hint) => `<div class="prompt"><span class="dir">${name}</span>${chevron}<span class="hint">${hint}</span><span class="mode">${name === "Claude" ? "Ask first" : "Workspace write"} ▾</span></div>`;
const hint = (a, done) => done ? "Ask, or tell it what to do" : a.ask.blocks ? "Or answer in your own words" : "Add something, or answer in your own words";
const bubble = (text, time = "") => `<div class="asked"><div>${text}</div>${time ? `<time>${time}</time>` : ""}</div>`;

const layouts = {
    // 1. A page: no gutter, a column to read, and what was done a line.
    document(name, a, done) {
        const list = done ? FILES.done : FILES.working[name];
        return `<div class="scroll"><div class="page">
            ${bubble(ASKED)}<button class="did">Read 1 file · 9s${chevron}</button><div class="words">${a.first}</div>
            ${bubble(TASK)}
            <button class="did">${done ? `${a.all} · ${a.total}` : `${a.did} · ${a.time}`}${chevron}</button>
            <div class="words">${done ? a.answer : a.note}</div>
            ${done ? `<div class="card"><div class="head"><b>${list.length} files changed</b> ${sum(list)}<button class="link">Review</button></div>${files(list)}</div>`
                : `<div class="live">${a.now ? `<div class="run">${ring}<code>${a.now[0]}</code><time>${a.now[1]}</time></div>` : ""}<div class="run plain">${a.now ? "" : `<span class="spin still"></span>`}<span>Step 3 of 5: ${PLAN[2][1]}</span>${chevron}</div></div>${ask(name, a.ask)}`}
            </div>${prompt(name, hint(a, done))}<div class="room"></div></div>`;
    },
    // 2. Only what's said in the conversation; what has one answer at a time is beside it.
    areas(name, a, done) {
        const list = done ? FILES.done : FILES.working[name];
        const part = (title, body, more = "") => `<section><h3>${title}<span>${more}</span></h3>${body}</section>`;
        return `<div class="scroll"><div class="page">
            ${bubble(ASKED)}<div class="words">${a.first}</div>
            ${bubble(TASK)}<div class="words">${done ? a.answer : a.note}</div>${done ? "" : ask(name, a.ask)}
            </div>${prompt(name, hint(a, done))}<div class="room"></div></div>
            <aside>${done ? "" : part("Now", a.now ? `<div class="run">${ring}<code>${a.now[0]}</code><time>${a.now[1]}</time></div><pre>${a.now[2]}</pre>` : `<p class="dim">Waiting for your answer</p>`)}
            ${part("To do", plan().replaceAll(done ? /class="(now)?"><i>/g : /$^/g, `class="done"><i>✓`), done ? "5 of 5" : "2 of 5")}
            ${part("Changes", files(list), sum(list))}
            ${part("Steps", `<div class="steps">${(done ? LAST : a.steps.slice(-4)).map(([k, t, more = ""]) => `<div class="${k}"><span>${t}</span><time>${more}</time></div>`).join("")}<button class="link">${done ? `All ${name === "Claude" ? 18 : 15}` : `${a.steps.length - 4} earlier`}</button></div>`, done ? a.total : a.time)}</aside>`;
    },
    // 3. The console: gutters and commands, but the answer set apart, and quiet steps.
    console(name, a, done) {
        const list = done ? FILES.done : FILES.working[name];
        const row = (icon, body, cls = "", more = "") => `<div class="row ${cls}"><span class="gut">${icon}</span><div>${body}</div><time>${more}</time></div>`;
        const step = ([k, t, more = "", output]) => k === "run" ? row(chevron, `<code>${t}</code>`, "cmd", `<em>✓</em> ${more}`) + (output && !done ? row("", `<pre>${output}</pre>`, "cmd out") : "")
            : k === "edit" ? row(chevron, `<code>${t}</code>`, "cmd", plus(...more.replace(/[+−]/g, "").split(" ")))
                : row("", t, "quiet");
        const diff = `<div class="diff">${DIFF.map(([is, t]) => `<div class="${is}">${t.replaceAll("\t", "    ")}</div>`).join("")}</div>`;
        const [read, acts] = [a.steps.filter(([k]) => k === "read" || k === "search"), a.steps.filter(([k]) => k === "run" || k === "edit")];
        return `<div class="scroll">
            ${row(chevron, ASKED, "asked", "9s")}${row("", "Read 1 file", "quiet")}<div class="words set">${a.first}</div>
            ${row(chevron, TASK, "asked", done ? a.total : a.time)}
            ${done ? row(chevron, a.all, "quiet fold") + `<div class="words set">${a.answer}</div>` + row(chevron, `${list.length} files changed`, "cmd", sum(list))
                : row(chevron, a.did.split(", edited")[0], "quiet fold") + step(acts[0]) + row("", diff, "cmd out") + acts.slice(1).map(step).join("")
                    + (a.now ? row(ring, `<code>${a.now[0]}</code>`, "cmd", a.now[1]) + row("", `<pre>${a.now[2]}</pre>`, "cmd out") : "") + `<div class="words set">${a.note}</div>` + ask(name, a.ask)}
            ${prompt(name, hint(a, done))}<div class="room"></div></div>`;
    },
};

const CSS = `
rag-agent { position: relative; & > .cells { visibility: hidden; } }
.mk { position: absolute; inset: 0; display: flex; background: var(--bg); color: var(--fg); font: 14px/1.5 var(--ui); z-index: 5;
  & * { box-sizing: border-box; } & button { font: inherit; color: inherit; background: none; border: 0; padding: 0; text-align: start; cursor: pointer; }
  & .scroll { flex: 1; min-width: 0; overflow-y: auto; overflow-x: hidden; } & .room { height: 25%; }
  & code, & pre { font: 12.5px/1.5 var(--mono); margin: 0; } & code { white-space: nowrap; } & p { margin: 0 0 9px; } & .dim { color: var(--dim-fg); }
  & .ch { width: 13px; height: 13px; fill: none; stroke: currentColor; stroke-width: 1.4; vertical-align: -2px; flex: none; }
  & time { color: var(--muted); font-size: 12px; font-variant-numeric: tabular-nums; white-space: nowrap; }
  & .plus { color: var(--ok); font-size: 12px; } & .minus { color: var(--err-fg); font-size: 12px; } & em { color: var(--ok); font-style: normal; }
  & .link { color: var(--accent); }
  & .spin { width: 11px; height: 11px; border-radius: 50%; border: 1.6px solid var(--border); border-top-color: var(--accent); flex: none; display: inline-block; &.still { border-color: var(--prompting-fg, #c80); } }
  & .words { & ul { margin: 0 0 9px; padding-left: 1.4em; } & li { margin: 2px 0; } & b { font-weight: 600; } & h4 { font: inherit; font-weight: 600; margin: 14px 0 4px; } & > :last-child { margin-bottom: 0; }
    & code { background: var(--bar); padding: 1px 4px; border-radius: 3px; }
    & table { border-collapse: collapse; margin: 0 0 9px; } & th, & td { text-align: left; padding: 3px 18px 3px 0; border-bottom: 1px solid var(--border); font-weight: 400; } & th { color: var(--dim-fg); } }
  & .run { display: flex; align-items: center; gap: 8px; & code { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } &.plain { color: var(--dim-fg); & span { flex: none; } } }
  & .file { display: flex; gap: 6px; align-items: baseline; width: 100%; padding: 2px 0; & > :first-child { flex: 1; font: 12.5px/1.5 var(--mono); overflow: hidden; text-overflow: ellipsis; } }
  & .plan { list-style: none; margin: 0; padding: 0; color: var(--dim-fg); & li { display: flex; gap: 7px; padding: 1px 0; } & i { font-style: normal; color: var(--ok); width: 12px; flex: none; } & .now { color: var(--fg); & i::before { content: "●"; color: var(--accent); font-size: 9px; vertical-align: 1px; } } }
  & .ask { border: 1px solid var(--border); border-radius: 8px; padding: 10px 14px 10px; background: var(--prompting); & .who { font-size: 12px; color: var(--dim-fg); margin: 0 0 2px; } & .q { margin: 0 0 6px; }
    & .option { display: block; width: 100%; padding: 5px 11px 6px; margin-top: 6px; border: 1px solid var(--stroke, var(--border)); border-radius: 6px; background: var(--surface, var(--bg)); & b { font-weight: 400; display: block; } & small { color: var(--dim-fg); font-size: 12px; display: block; line-height: 1.35; } } }
  & .prompt { display: flex; align-items: center; gap: 7px; padding: 7px 10px; border-top: 1px solid var(--border); position: sticky; bottom: 0; background: var(--bg); z-index: 2; & .dir, & .ch { color: var(--accent); } & .dir { font-weight: 600; } & .hint { flex: 1; color: var(--muted); } & .mode { color: var(--dim-fg); font-size: 12px; } }

  /* 1 and 2: a page. */
  & .page { max-width: 700px; margin: 0 auto; padding: 18px 24px 18px;
    & .asked { background: var(--bar); border-radius: 8px; padding: 9px 14px; margin: 0 -14px 10px; white-space: pre-wrap; } & .words + .asked { margin-top: 24px; }
    & .words { font-size: 14.5px; line-height: 1.58; }
    & .did { display: block; color: var(--muted); font-size: 12.5px; margin: 0 0 6px; & .ch { margin-left: 3px; } }
    & .live { margin: 10px 0 0; display: grid; gap: 4px; font-size: 13px; }
    & .ask { margin: 14px -14px 0; }
    & .card { margin: 14px -14px 0; border: 1px solid var(--border); border-radius: 8px; padding: 7px 14px; & .head { display: flex; gap: 6px; align-items: baseline; & b { font-weight: 600; } & .link { margin-left: auto; } } } }

  &:not(.console) .prompt { padding-inline: max(24px, calc(50% - 326px)); } &.areas .prompt { padding-inline: 28px 14px; }
  & .card .head { padding-bottom: 2px; }

  /* 2: beside it. */
  & aside { width: 292px; flex: none; border-left: 1px solid var(--border); overflow: hidden; padding: 4px 14px; font-size: 13px; background: var(--bg);
    & section { padding: 9px 0 11px; & + section { border-top: 1px solid var(--border); } & p { margin: 0; } & pre { color: var(--dim-fg); font-size: 11.5px; padding: 3px 0 0 19px; overflow: hidden; tab-size: 2; } }
    & h3 { font: inherit; font-weight: 600; margin: 0 0 4px; display: flex; & span { margin-left: auto; font-weight: 400; color: var(--muted); font-size: 12px; } }
    & .steps { color: var(--dim-fg); & > div { display: flex; gap: 8px; & span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } } & .run span, & .edit span { font: 12.5px/1.55 var(--mono); } } }
  &.areas .page { padding-inline: 28px; }

  /* 3: the console. */
  &.console { & .row { display: grid; grid-template-columns: 22px 1fr auto; padding: 2px 10px 2px 0; & > div { min-width: 0; overflow: hidden; } & .gut { padding-left: 5px; } }
    & .row.asked { background: var(--bar); border-top: 1px solid var(--border); & > div { white-space: pre-wrap; } }
    & .quiet { color: var(--muted); font-size: 12.5px; padding-block: 1px; }
    & .cmd { & code { white-space: nowrap; } & pre { color: var(--dim-fg); tab-size: 8; } &.out { padding-top: 0; } & .spin { margin: 5px 0 0 1px; } }
    & .words.set { margin: 8px 24px 14px 22px; max-width: 660px; font-size: 14.5px; line-height: 1.58; }
    & .diff { font: 12.5px/1.45 var(--mono); white-space: pre; & .removed { background: color-mix(in srgb, var(--err-fg) 10%, transparent); } & .added { background: color-mix(in srgb, var(--ok) 13%, transparent); } }
    & .ask { border-width: 1px 0; border-radius: 0; padding-left: 22px; } }
}`;

test("mockups", async () => {
    const {url} = await startServer({args: ["-agent", `${process.execPath} ${fileURLToPath(new URL("e2e/fake-agent.js", import.meta.url))}`]});
    const w = await openWindow(url, "gnome");
    const {page} = w;
    await page.addStyleTag({content: CSS});
    await page.setViewportSize({width: WIDTH, height: HEIGHT});
    await w.menu("New agent tab");
    await page.getByLabel("Mode").waitFor({state: "attached"});
    await page.waitForTimeout(300);
    const cdp = await page.context().newCDPSession(page);
    for (const [layout, draw] of Object.entries(layouts)) for (const [name, a] of Object.entries(agents)) for (const done of [false, true]) {
        await page.evaluate(({layout, name, done, html}) => {
            const view = document.querySelector("rag-agent");
            Object.assign(view.agent, {name, title: "Expired cache entries", state: done ? "ready" : "working"});
            view.agent.changed();
            document.querySelector(".mk")?.remove();
            const el = document.createElement("div");
            el.className = `mk ${layout}`;
            el.innerHTML = html;
            view.append(el);
            const scroll = el.querySelector(".scroll"), prompt = el.querySelector(".prompt");
            el.querySelector(".room").style.height = `${Math.max(0, scroll.clientHeight * 0.25 - prompt.offsetHeight)}px`;
            scroll.scrollTop = scroll.scrollHeight;
        }, {layout, name, done, html: draw(name, a, done)});
        await page.waitForTimeout(150);
        const shot = await cdp.send("Page.captureScreenshot", {format: "png", clip: {x: 0, y: 0, width: WIDTH, height: HEIGHT, scale: 2}});
        writeFileSync(`${out}/${layout}-${name.toLowerCase()}-${done ? "done" : "working"}.png`, Buffer.from(shot.data, "base64"));
    }
    await page.close();
});
