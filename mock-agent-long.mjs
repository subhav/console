// Long questions, ones nobody typed, a long draft, and whose a conversation is:
// drawn into the agent's tab of claude/acp, by its own code where that's possible.
import {startServer, openWindow} from "./e2e/harness.js";
import {mkdirSync, writeFileSync} from "node:fs";
import {test} from "node:test";
import {fileURLToPath} from "node:url";

const out = "mockups";
mkdirSync(out, {recursive: true});

const LONG = `The cache returns entries after they've expired. Fix that, and while you're there go through the rest of the package against these notes:

- Get should treat an expired entry as missing, and remove it.
- Set with a zero duration means "never expires". Today it means "expired already".
- Len counts expired entries. Decide which is right, and say why in the comment.
- The janitor goroutine leaks if Close is called twice. Make Close safe to call again.
- now should be a field, so tests don't sleep. Some already do it that way.

For the tests:

- One table for Get and Set, by duration, with the clock moved by hand.
- One for the janitor, with -race on.
- Don't delete TestExpireOld, even though it looks redundant: it caught a real bug.

Constraints:

- No new dependencies.
- The exported API stays as it is; server and cli both use it.
- Keep each commit small enough to review on a phone.

When you're done, run everything, and give me a summary I can paste in the pull request.`;
const PASTE = "Rewrite this page of the docs so that it matches what the cache does now. Keep its headings, as other pages link to them. The part on expiry is the one that's wrong:";
const did = (toolCallId, kind, title, more = {}, output = "", exitCode) => ({is: "did", call: {toolCallId, kind, title, status: "completed", ...more}, output, exitCode, began: 1, ended: 1201});
const run = (id, command, output, code = 0) => did(id, "execute", command, {rawInput: {command}, status: code ? "failed" : "completed"}, output, code);
const said = (text) => ({is: "said", text});
const minutes = (n) => ({began: 1, ended: 1 + n * 60000, over: true, version: 1});
const work = [did("a", "read", "Read cache/cache.go"), did("b", "read", "Read cache/cache_test.go"), did("c", "edit", "Edit cache/cache.go"), run("d", "go test ./cache", "ok")];
const ANSWER = `All of it is done, in four commits:

- **Get** removes an expired entry, and says there's none.
- **Set** with a zero duration keeps an entry for good.
- **Len** leaves out what has expired, as Get wouldn't return it.
- **Close** can be called again.

| Test | What it covers |
| --- | --- |
| \`TestDurations\` | Get and Set, with the clock moved by hand |
| \`TestJanitor\` | closing twice, and with \`-race\` |

I kept \`TestExpireOld\`. One thing to decide: \`server\` calls \`Len\` for its status page, so the number there will go down a little.`;

const CSS = `
rag-agent.new {
  & .question { font-weight: 600; }
  & .question.long { font-weight: 400; display: block; max-height: 6em; overflow: hidden; max-width: 60em; }
  & .stuck .question.long { max-height: none; white-space: nowrap; text-overflow: ellipsis; }
  & .stuck .question.long + .more { display: none; }
  & .cell.input > .body > .more { margin-top: 1px; }
  & .notice { display: flex; align-items: center; gap: 6px; padding: 5px 12px 5px 6px; border-top: 1px solid var(--border); font: italic var(--small); color: var(--muted);
    & svg { width: var(--icon); height: var(--icon); } & span { flex: 1; } & b { font: var(--mono-size) var(--mono); color: var(--dim-fg); } & i { font-style: normal; } }
  & .paste { display: inline-flex; align-items: center; gap: 6px; margin: 2px 0 4px; padding: 1px 4px 1px 8px; border: 1px solid var(--border); border-radius: 5px; font: var(--small); color: var(--dim-fg); & b { font-weight: 400; color: var(--fg); } }
  & .elsewhere { display: flex; align-items: center; gap: 8px; padding: 8px 12px 8px var(--gutter); border-top: 1px solid var(--border); font: var(--words); color: var(--dim-fg); position: sticky; bottom: 0; background: var(--bg);
    & b { font-weight: 600; color: var(--fg); } & span { flex: 1; } }
  & .live { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--ok); }
  & .recent button .where { color: var(--dim-fg); display: inline-flex; align-items: center; gap: 6px; }
  & .recent button { align-items: center; }
}`;

test("mockups", async () => {
    const {url} = await startServer({args: ["-agent", `${process.execPath} ${fileURLToPath(new URL("e2e/fake-agent.js", import.meta.url))}`]});
    const w = await openWindow(url, "gnome");
    const {page} = w;
    await page.addStyleTag({content: CSS});
    const cdp = await page.context().newCDPSession(page);
    const WIDTH = 980;
    /** Shows turns in the tab, as it has them, then changes what isn't built. */
    const show = async (height, turns, title, change = () => {}, arg = null) => {
        await page.setViewportSize({width: WIDTH, height});
        await page.evaluate(({turns, title}) => {
            const view = document.querySelector("rag-agent");
            view.classList.remove("new");
            view.querySelectorAll(".mock").forEach((e) => e.remove());
            Object.assign(view.agent, {turns: [], name: "Claude", id: "x"});
            view.agent.changed();
            setTimeout(() => {
                Object.assign(view.agent, {turns, title, state: "ready", queue: []});
                view.agent.changed();
            }, 50);
        }, {turns, title});
        await page.waitForTimeout(150);
        await page.evaluate(change, arg);
        await page.waitForTimeout(200);
    };
    const snap = async (name) => {
        const {height} = page.viewportSize();
        const shot = await cdp.send("Page.captureScreenshot", {format: "png", clip: {x: 0, y: 0, width: WIDTH, height, scale: 2}});
        writeFileSync(`${out}/${name}.png`, Buffer.from(shot.data, "base64"));
    };
    await page.setViewportSize({width: WIDTH, height: 560});
    await w.menu("New agent tab");
    const agent = page.locator("rag-agent");
    await agent.locator("textarea").waitFor();
    await page.waitForTimeout(500);

    const long = {text: LONG, about: null, parts: [...work, said(ANSWER)], ...minutes(14)};
    const next = {text: "Which commit has the change to Len?", about: null, parts: [said("The third, `cache: Len counts what Get would return`.")], ...minutes(.1)};
    const scroll = (to) => {
        const view = document.querySelector("rag-agent"), cells = view.querySelector(".cells");
        view.follows = false;
        const answer = view.querySelector(".words");
        cells.scrollTop = to === "top" ? 0 : answer.offsetTop - to;
    };
    const fold = () => {
        const view = document.querySelector("rag-agent");
        view.classList.add("new");
        for (const q of view.querySelectorAll(".turn .question")) {
            const lines = q.textContent.split("\n").filter(Boolean);
            if (lines.length < 5) continue;
            q.textContent = lines.join("\n"); // no room for blank ones
            q.classList.add("long");
            q.insertAdjacentHTML("afterend", `<button type="button" class="more mock">${lines.length - 3} more lines</button>`);
        }
    };

    // As it is: the question is over its own answer.
    await show(560, [long, next], "Fix cache expiry");
    await page.evaluate(scroll, 380);
    await page.waitForTimeout(200);
    await snap("agent-long-now");

    // At rest: its start, and what shows the rest.
    await show(560, [long, next], "Fix cache expiry", fold);
    await page.evaluate(scroll, "top");
    await snap("agent-long");
    // Scrolled past: a line.
    await page.evaluate(() => {
        const view = document.querySelector("rag-agent");
        view.querySelector(".turn > .cell.input").classList.add("stuck");
        view.follows = false;
        view.querySelector(".cells").scrollTop = 120;
    });
    await page.waitForTimeout(200);
    await snap("agent-long-scrolled");

    // What nobody typed is a line, not a question.
    const asked = {text: "Run the whole suite in the background, and have someone look at the janitor", about: null, parts: [said("Both are going. I’ll go on with the docs meanwhile.")], ...minutes(.4)};
    const after = {text: "", about: null, parts: [said("Everything passes, 412 tests in 1m 52s.")], ...minutes(.1)};
    const report = {text: "", about: null, parts: [did("e", "edit", "Edit cache/janitor.go"), run("f", "go test -race ./cache", "ok  \texample/cache\t1.310s"), said("The review found one more leak: a janitor started by `Set` after `Close`. That’s fixed too, with a test.")], ...minutes(2)};
    await show(420, [asked, after, report], "Fix cache expiry", () => {
        const view = document.querySelector("rag-agent");
        view.classList.add("new");
        const icon = view.querySelector(".cell.input .gutter svg").outerHTML;
        const [, a, b] = view.querySelectorAll(".turn");
        a.insertAdjacentHTML("afterbegin", `<div class="notice mock">${icon}<span>Finished in the background: <b>go test ./...</b></span></div>`);
        b.insertAdjacentHTML("afterbegin", `<div class="notice mock">${icon}<span>Report from an agent: “Review the janitor”, 64 lines</span></div>`);
        a.style.borderTop = b.style.borderTop = "0";
    });
    await snap("agent-notices");

    // A draft: what's pasted is kept apart, and it never has more than a third of the window.
    await show(480, [next], "Fix cache expiry", (text) => {
        const view = document.querySelector("rag-agent");
        view.classList.add("new");
        const area = view.querySelector("textarea");
        area.value = text;
        area.dispatchEvent(new Event("input", {bubbles: true}));
        area.insertAdjacentHTML("beforebegin", `<span class="paste mock"><b>Pasted text</b> 143 lines ${'<svg viewBox="0 0 10 10" width="9" height="9" stroke="currentColor"><path d="M2 2L8 8M8 2L2 8"/></svg>'}</span>`);
        area.style.flexBasis = "100%";
        area.focus();
    }, PASTE);
    await snap("agent-draft");

    // Whose it is: here, another's.
    const going = {text: "Now update the docs, and run everything", about: null, parts: [did("g", "read", "Read docs/cache.md"), did("h", "edit", "Edit docs/cache.md"), {...run("i", "go test ./...", "ok  \texample/api\t0.012s\nok  \texample/cache\t0.061s\n"), call: {toolCallId: "i", kind: "execute", title: "go test ./...", status: "in_progress", rawInput: {command: "go test ./..."}}, began: Date.now() - 41000, ended: undefined}], began: Date.now() - 192000, over: false, version: 1};
    await show(480, [{...long, text: "Fix cache expiry", parts: [...work, said("Get now removes an expired entry, and says there’s none.")]}, going], "Fix cache expiry", () => {
        const view = document.querySelector("rag-agent");
        view.classList.add("new");
        view.querySelector(".stop")?.remove();
        const prompt = view.querySelector(".cell.current");
        prompt.style.display = "none";
        prompt.insertAdjacentHTML("beforebegin", `<div class="elsewhere mock"><i class="live"></i><span><b>Open in another program.</b> Shown as it goes. Close it there to go on with it here.</span></div>`);
    });
    await snap("agent-elsewhere");

    // All there have been, and which are open.
    await page.evaluate(() => {
        const view = document.querySelector("rag-agent");
        view.querySelectorAll(".mock").forEach((e) => e.remove());
        view.querySelector(".cell.current").style.display = "";
        const area = view.querySelector("textarea");
        area.value = area.style.flexBasis = "";
        area.dispatchEvent(new Event("input", {bubbles: true}));
        const ago = (m) => new Date(Date.now() - m * 60000).toISOString();
        Object.assign(view.agent, {turns: [], title: "", id: "", dir: view.agent.home + "/project", recent: [["Port the CLI flags to the new parser", 0], ["Fix cache expiry", 2], ["Why is CI slower than local?", 1500], ["Set up the release notes", 4400]].map(([title, m], i) => ({sessionId: `${i}`, title, updatedAt: ago(m)}))});
        view.agent.changed();
    });
    await page.setViewportSize({width: WIDTH, height: 320});
    await page.waitForTimeout(200);
    await page.evaluate(() => {
        const view = document.querySelector("rag-agent");
        const [a, b] = view.querySelectorAll(".recent button");
        a.querySelector(".when").innerHTML = '<span class="where"><i class="live"></i>Working, in another program</span>';
        b.querySelector(".when").innerHTML = '<span class="where"><i class="live"></i>Open in another tab</span>';
    });
    await snap("agent-list");
    await page.close();
});
