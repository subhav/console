// Conversations with a coding agent: a fake one (fake-agent.js), in its place.
import {test} from "node:test";
import assert from "node:assert/strict";
import {execFileSync} from "node:child_process";
import {mkdirSync, mkdtempSync, readFileSync, rmSync, utimesSync, writeFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {startServer, openWindow, sessions, until, PIXEL, skip} from "./harness.js";

const fake = `${process.execPath} ${new URL("fake-agent.js", import.meta.url).pathname}`;

/** Waits for something outside a page, which is to come. @param {() => boolean} done */
async function holds(done) {
    await until(done);
    assert.ok(done(), String(done));
}

/** The conversation that's in front in a page. @param {import("playwright").Page} page */
function conversation(page) {
    const agent = page.locator(".tab-page:not(.behind) rag-agent");
    const input = agent.getByLabel("Ask the agent");
    return {
        agent, input,
        turns: agent.locator(".turn"),
        last: agent.locator(".turn").last(),
        ask: async (/** @type {string} */ text) => {
            await input.fill(text);
            await input.press("Enter");
        },
        /** Until it's done. */
        idle: () => agent.locator(".turn.running").waitFor({state: "detached"}),
        /** What it says and does, a line each, as it's shown. */
        shown: () => agent.locator(".turn").last().locator(":scope > .asked .question, :scope > .fold, :scope > .words, :scope > .asks .input > .body").allInnerTexts(),
    };
}

test("a conversation in a tab", {skip}, async (t) => {
    const {url, home} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {page} = w;
    const c = conversation(page);
    const {agent, input, last, ask, idle, shown} = c;
    const front = page.locator("rag-tabbar .tab.front");

    /** The home folder, as the address lists it. */
    const listed = async () => {
        await page.getByLabel("Recent folders").click();
        const said = await page.locator("#offered .choice", {has: page.getByText("~", {exact: true})}).innerText();
        await page.keyboard.press("Escape");
        await input.focus();
        return said.trim().replace(/\s+/g, " ");
    };

    await t.test("starts in the shell's folder, to be asked something", async () => {
        await w.menu("New agent tab");
        await agent.getByLabel("Model").waitFor();
        assert.equal(await front.innerText(), "New conversation - Fake");
        assert.ok(await input.evaluate((el) => el === document.activeElement));
        assert.equal(await page.getByLabel("Address").inputValue(), "~/project");
        assert.equal(await agent.locator(".recent").count(), 0);
        assert.equal(await listed(), "~");
    });

    await t.test("shows what it does as it goes on", async () => {
        await ask("Fix this");
        await agent.locator(".asks").waitFor();
        assert.deepEqual(await shown(), [
            "Fix this", "Read 2 files", "Get never compares an entry’s expiry with the time.",
            "Edited 1 file, ran 1 command", "git push origin fix-expiry",
        ]);
        await last.locator(".fold").last().click();
        assert.deepEqual(await last.locator(".diff > :not(.same)").allInnerTexts(), [
            "\treturn e.value, ok", "\tif !ok || c.now().After(e.expires) {", "\t\treturn nil, false", "\t}", "\treturn e.value, true",
        ]);
        assert.match(await last.locator(".does", {hasText: "go test"}).innerText(), /ok\s+example\/cache\s+0\.004s/);
    });

    await t.test("a folder opens in a new tab, as the list of them says: it stays in its own", async () => {
        assert.equal(await listed(), "~ new tab");
    });

    await t.test("has what needs allowing allowed, in its own words, and not by Enter", async () => {
        await input.press("Enter");
        const asks = agent.locator(".asks");
        assert.equal(await asks.locator(".who").innerText(), "Fake asks to run this");
        assert.deepEqual(await asks.getByRole("button").allInnerTexts(), ["Allow", "Always Allow", "Deny"]);
        assert.equal(await front.locator(".state.asking").count(), 1);
        await asks.getByRole("button", {name: "Allow", exact: true}).click();
        await idle();
        assert.ok(await input.evaluate((el) => el === document.activeElement));
    });

    await t.test("folds what it did, once it's done, over the answer", async () => {
        const answer = "Expired entries are no longer returned, and TestExpire passes. I’ve pushed it as fix-expiry.";
        assert.deepEqual((await shown()).map((s) => s.replace(/ · [\d.]+s$/, "")), ["Fix this", "Read 2 files, edited 1, ran 2 commands", answer]);
        assert.match(await last.locator(".edited").innerText(), /^1 file changed\s*\+4 −1\s*Review\s*cache\/cache\.go\s*\+4 −1$/);
        assert.equal(await front.innerText(), "Fix this - Fake");
        await last.locator(".fold").last().click();
        assert.deepEqual(await last.locator(".unfolded .does > .input > .body").allInnerTexts(), ["Edit cache/cache.go", "go test ./cache", "git push origin fix-expiry"]);
        assert.match(await last.locator(".does", {hasText: "git push"}).innerText(), /\[new branch\]/);
        await last.locator(".fold").last().click();
        assert.equal(await last.locator(".unfolded").count(), 0);
    });

    await t.test("shows the end of a command's output, and the rest if it's asked to", async () => {
        await ask("Test everything");
        await agent.locator(".working", {hasText: "go vet ./..."}).waitFor();
        await last.locator(".fold").last().click();
        const test = last.locator(".does", {hasText: "go test"});
        await last.locator(".does", {hasText: "go vet"}).waitFor();
        assert.equal(await test.locator(".more").innerText(), "33 more lines above");
        assert.match(await test.innerText(), /example\/p39.*\s*FAIL/);
        assert.equal(await test.locator(".exit").innerText(), "1");
        assert.equal(await last.locator(".does", {hasText: "go vet"}).locator(".stdout .body").innerText(), "50%\n");
        await test.locator(".more").click();
        assert.match(await test.innerText(), /example\/p0\b/);
        assert.equal(await test.locator(".more").count(), 0);
    });

    await t.test("asks what's added once it's done; or it's the user's again, if it's stopped", async () => {
        await ask("one more thing");
        await ask("not this");
        const queued = agent.locator(".queued");
        assert.deepEqual(await queued.locator(".question").allInnerTexts(), ["one more thing", "not this"]);
        await queued.last().getByRole("button").click();
        await input.press("Escape");
        await agent.getByText("Stopped").waitFor();
        assert.equal(await input.inputValue(), "one more thing");
        assert.equal(await queued.count(), 0);
        await input.fill("");
        await ask("edit");
        await agent.locator(".asks").waitFor();
        await ask("go on");
        await agent.getByText("You said: go on").waitFor();
        assert.match(await c.turns.nth(2).innerText(), /Answered cancelled, in ask\./);
    });

    await t.test("has its earlier questions again, by Up", async () => {
        await input.press("ArrowUp");
        assert.equal(await input.inputValue(), "go on");
        await input.press("ArrowUp");
        assert.equal(await input.inputValue(), "edit");
        await input.press("ArrowDown");
        await input.press("ArrowDown");
        assert.equal(await input.inputValue(), "");
    });

    await t.test("goes to its questions by the keys for commands", async () => {
        await page.setViewportSize({width: 900, height: 300});
        /** Which question is at the top. @param {string} text */
        const top = (text) => page.waitForFunction((text) => {
            const cells = /** @type {HTMLElement} */ (document.querySelector(".tab-page:not(.behind) rag-agent .cells"));
            const {left, top, width} = cells.getBoundingClientRect();
            return document.elementFromPoint(left + width / 2, top + 10)?.closest(".turn")?.querySelector(".question")?.textContent === text;
        }, text);
        for (let i = 0; i < 4; i++) await page.keyboard.press("Control+ArrowUp");
        await top("Fix this");
        await page.keyboard.press("Control+ArrowDown");
        await top("Test everything");
    });

    await t.test("is there again after a reload", async () => {
        const before = await agent.locator(".turn .question").allInnerTexts();
        await page.reload();
        await page.locator("rag-tabbar .tab", {hasText: "Fix this"}).click();
        await agent.locator(".turn").nth(3).waitFor();
        assert.deepEqual(await agent.locator(".turn .question").allInnerTexts(), before);
    });

    await t.test("can be found again, and gone on with", async () => {
        await page.locator("rag-tabbar .tab.front .close").click();
        await w.menu("New agent tab");
        const recent = agent.locator(".recent button");
        await recent.waitFor();
        assert.match(await recent.innerText(), /^Fix this\s+just now$/);
        await input.press("ArrowUp");
        await page.keyboard.press("Enter");
        await agent.getByText("You said: go on").waitFor();
        await ask("some more");
        await agent.getByText("You said: some more").waitFor();
        await idle();
        await w.menu("New agent tab");
        await recent.waitFor();
        assert.equal(await recent.count(), 1, "it's the same one");
    });

    await t.test("has what another program has added to it since, once one's back", async () => {
        const store = join(home, ".fake-agent.json");
        const kept = JSON.parse(readFileSync(store, "utf8"));
        const [conversation] = /** @type {any[]} */ (Object.values(kept));
        conversation.updates.push({sessionUpdate: "user_message_chunk", messageId: "t1", content: {type: "text", text: "from a terminal"}});
        conversation.updatedAt = new Date(Date.now() + 1000).toISOString();
        writeFileSync(store, JSON.stringify(kept));
        await page.locator("rag-tabbar .tab", {hasText: "Fix this"}).click();
        await agent.locator(".question", {hasText: "from a terminal"}).waitFor();
    });

    await t.test("begins in another folder, if one's gone to first", async () => {
        await w.menu("New agent tab");
        await agent.locator(".recent").waitFor();
        await page.getByLabel("Address").fill("~");
        await page.keyboard.press("Enter");
        await agent.locator(".recent").waitFor({state: "detached"});
        await page.waitForFunction(() => /** @type {HTMLInputElement} */ (document.querySelector("rag-navbar input")).value === "~");
        assert.equal(await page.locator("rag-tabbar .tab").count(), 4);
    });
});

test("the address fits its folder, and then the conversation", {skip}, async () => {
    const {url, dir} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    mkdirSync(join(dir, "source/console-things/packages/window-manager"), {recursive: true});
    const w = await openWindow(url);
    const {page} = w;
    await w.run("cd source/console-things/packages/window-manager");
    await w.menu("New agent tab");
    const c = conversation(page);
    await c.agent.getByLabel("Model").waitFor();
    await c.ask("Explain why Len counts expired entries");
    const address = page.getByLabel("Address");
    const fits = async (/** @type {number} */ width, /** @type {RegExp} */ shown) => {
        await page.setViewportSize({width, height: 400});
        await page.waitForFunction((shown) => new RegExp(shown).test(/** @type {HTMLInputElement} */ (document.querySelector("rag-navbar input")).value), shown.source);
        // Its own width, with no gap before what's after it.
        const [input, within] = await Promise.all([address, page.locator("rag-navbar .within")].map(async (l) => await l.boundingBox() ?? assert.fail()));
        assert.ok(Math.abs(input.x + input.width - within.x) < 1);
        assert.ok(await address.evaluate((el) => el.scrollWidth <= el.clientWidth));
    };
    await fits(1200, /^~\/project\/source\/console-things\/packages\/window-manager$/);
    await fits(620, /^~\/…\/.*window-manager$/);
    await fits(1200, /^~\/project\/source\/console-things\/packages\/window-manager$/);
});

test("a shell's address finds conversations, with no agent started", {skip}, async (t) => {
    const config = mkdtempSync(join(tmpdir(), "console-e2e-claude-"));
    t.after(() => rmSync(config, {recursive: true}));
    const command = join(config, "claude-agent-acp"); // whose files are known
    writeFileSync(command, `#!/bin/sh\nexec ${fake}\n`, {mode: 0o755});
    const {url, home, dir, env} = await startServer({args: ["-agent", command], env: {CLAUDE_CONFIG_DIR: config}, settings: {experiments: ["agents"], shortcuts: [{name: "Home", folder: "~", run: "ls"}]}});
    /** @type {Record<string, object>} */
    const kept = {};
    const past = (/** @type {string} */ n, /** @type {string} */ cwd, /** @type {number} */ hours, /** @type {string} */ title, /** @type {string} */ answer) => {
        const id = `${n.repeat(8)}-1111-1111-1111-111111111111`, at = new Date(Date.now() - hours * 3600e3);
        const folder = join(config, "projects", cwd.replace(/[^a-zA-Z0-9]/g, "-")), file = join(folder, `${id}.jsonl`);
        mkdirSync(folder, {recursive: true});
        writeFileSync(file, [{type: "user", cwd, message: {content: title}}, {type: "assistant", cwd, message: {content: [{type: "text", text: answer}]}}].map((r) => `${JSON.stringify(r)}\n`).join(""));
        utimesSync(file, at, at);
        const said = (/** @type {string} */ kind, /** @type {string} */ text) => ({sessionUpdate: `${kind}_message_chunk`, messageId: kind, content: {type: "text", text}});
        kept[id] = {cwd, title, updatedAt: at.toISOString(), updates: [said("user", title), said("agent", answer)]};
    };
    past("a", dir, 2, "Why is Len so high?", "An expired entry stays in the map.");
    past("b", dir, 22, "Split the parser out", "Done: the parser has a file of its own.");
    past("c", home, 5, "Rename the backups", "The expired ones too?");
    writeFileSync(join(home, ".fake-agent.json"), JSON.stringify(kept));
    const w = await openWindow(url);
    const {page} = w;
    await w.idle();
    const address = page.getByLabel("Address"), rows = page.locator("#offered .choice"), scope = page.locator("rag-navbar .scope");
    const list = async (/** @type {string[]} */ want, which = /\bago\b|Space|Nothing/) => {
        const shown = () => rows.filter({hasText: which}).locator(".text").allInnerTexts().then((all) => all.map((text) => text.replace(/\s*\n\s*/, " | ")));
        for (let i = 0; i < 80 && String(await shown()) !== String(want); i++) await page.waitForTimeout(50);
        assert.deepEqual(await shown(), want);
    };

    await t.test("the folder's, and others by their names", async () => {
        await page.keyboard.press("Alt+d");
        await list(["Why is Len so high?", "Split the parser out", "Search conversations…"]);
        await page.keyboard.type("the");
        await list(["Split the parser out", "Rename the backups"]);
        assert.match(await rows.last().innerText(), /~ · 5h ago/);
    });

    await t.test("after a space, by what's said in them", async () => {
        await page.keyboard.press("Control+a");
        await page.keyboard.press("Space");
        await scope.waitFor();
        assert.equal(await scope.innerText(), "~/project");
        await list(["Why is Len so high?", "Split the parser out"]);
        await page.keyboard.type("expired");
        await list(["Why is Len so high? | An expired entry stays in the map."]);
        assert.equal(await rows.locator("b").innerText(), "expired");
        await page.keyboard.press("Control+a");
        await page.keyboard.type("nowhere");
        await list(["Nothing found"]);
        await page.keyboard.press("Control+a");
        await page.keyboard.press("Backspace");
        await page.keyboard.press("Backspace");
        assert.equal(await address.inputValue(), "~/project", "out of it again");
        assert.equal(await scope.count(), 0);
        // In another folder; but a space in a folder's name is that.
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        await w.run("mkdir 'a b'");
        await page.keyboard.press("Alt+d");
        await page.keyboard.type("~/project/a");
        await page.keyboard.type(" ");
        await rows.getByText("~/project/a b").waitFor();
        assert.equal(await scope.count(), 0);
        await page.keyboard.press("Control+a");
        await page.keyboard.type("~/project/a"); // as Tab leaves it, though its name has a space
        await rows.getByText("~/project/a b").waitFor();
        await page.keyboard.press("Tab");
        await page.waitForFunction(() => /** @type {HTMLInputElement} */ (document.querySelector("rag-navbar input")).value === "~/project/a b/");
        await page.keyboard.press("Space");
        await scope.getByText("~/project/a b").waitFor();
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        await page.keyboard.press("Alt+d"); // one that's selected
        await rows.getByText("~", {exact: true}).waitFor();
        const selected = page.locator("#offered [aria-selected=true] .text");
        do await page.keyboard.press("ArrowDown"); while (await selected.innerText() !== "~");
        await page.keyboard.press("Space");
        await list(["Rename the backups"]);
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        await page.keyboard.press("Alt+d"); // or a shortcut's, whatever it runs
        await rows.getByText("Home").waitFor();
        do await page.keyboard.press("ArrowDown"); while (await selected.innerText() !== "Home");
        await page.keyboard.press("Space");
        await scope.getByText("~", {exact: true}).waitFor();
        await list(["Rename the backups"]);
        await page.keyboard.press("Backspace");
        await page.keyboard.press("Control+a");
        await page.keyboard.type("~ expired");
        await list(["Rename the backups | The expired ones too?"]);
        assert.equal(await scope.innerText(), "~");
        assert.equal(sessions(env).filter((l) => l.includes("agent")).length, 0, "none was started to look");
    });

    await t.test("and takes one out, or goes to what was found in it", async () => {
        await page.keyboard.press("Control+a");
        await page.keyboard.press("Backspace");
        await list(["Rename the backups"]);
        await page.keyboard.press("ArrowDown");
        await page.keyboard.press("Shift+Delete");
        await rows.getByText("No conversations").waitFor();
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        await page.keyboard.press("Alt+d");
        await page.keyboard.type("~/project expired"); // however soon Enter comes
        await page.keyboard.press("Enter");
        const agent = page.locator(".tab-page:not(.behind) rag-agent");
        await agent.locator(".find").getByText("1 of 1").waitFor();
        assert.equal(await agent.locator(".find input").inputValue(), "expired");
        assert.equal(await page.locator("rag-navbar .within").innerText(), "Why is Len so high?");
        assert.equal(await page.locator("rag-tabbar .tab").count(), 2);
        // Folders are found there too, with no shell to ask.
        await page.keyboard.press("Alt+d");
        await page.keyboard.type("~/proj");
        await page.keyboard.press("Tab");
        await rows.getByText("~/project/a b").waitFor();
        assert.equal(await address.inputValue(), "~/project/");
    });
});

test("it goes on without its tab", {skip}, async (t) => {
    const {url, home, env, proc} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {page} = w;
    const {agent, last, ask, idle, shown} = conversation(page);
    const running = () => sessions(env).filter((l) => l.includes(" agent "));
    const detach = async () => {
        await page.locator("rag-tabbar .tab.front").click({button: "right"});
        await page.getByRole("menuitem", {name: "Detach session"}).click();
        await agent.waitFor({state: "detached"});
    };
    await w.menu("New agent tab");
    await ask("Fix this");
    await agent.locator(".asks").waitFor();

    await t.test("through a reload, and it still waits for what it asked", async () => {
        const before = await shown();
        await page.reload();
        await agent.locator(".asks").waitFor();
        assert.deepEqual(await shown(), before);
        assert.equal(running().length, 1);
        await agent.getByRole("button", {name: "Allow", exact: true}).click();
        await agent.getByText("I’ve pushed it").waitFor();
        await idle();
    });

    await t.test("and a lost connection, with what's unfolded as it was", async () => {
        await ask("Take a while");
        await agent.getByText("On it.").waitFor();
        await agent.locator(".fold").first().click();
        await agent.locator(".unfolded").waitFor();
        const [mux] = execFileSync("pgrep", ["-P", String(proc.pid), "-f", "mux"], {encoding: "utf8"}).split("\n");
        process.kill(Number(mux));
        await agent.getByText("Reconnecting…").waitFor();
        writeFileSync(join(home, "done"), "");
        await agent.getByText("There.").waitFor();
        await idle();
        assert.equal(await agent.locator(".unfolded").count(), 1);
        assert.equal(await agent.locator(".turn").count(), 2);
        assert.equal(running().length, 1);
    });

    await t.test("detached, it's listed by what it's doing, and gone back to", async () => {
        rmSync(join(home, "done"));
        await ask("Take a while");
        await agent.getByText("On it.").last().waitFor();
        await detach();
        await page.getByText("its session is still running").waitFor();
        await page.getByRole("button", {name: "Sessions"}).click();
        const row = page.locator(".picker.under [role=option]");
        await row.locator(".state.busy").waitFor();
        assert.match(await row.innerText(), /^\s*Fix this/);
        writeFileSync(join(home, "done"), "");
        await row.locator(".state.done").waitFor();
        assert.match(await row.innerText(), /Finished/);
        await page.keyboard.press("Enter");
        await last.getByText("There.").waitFor();
        await idle();
        await ask("more");
        await agent.getByText("You said: more").waitFor();
        await idle();
    });

    await t.test("and from Recent, too", async () => {
        await detach();
        await w.menu("New agent tab");
        await agent.locator(".recent button").click();
        await agent.getByText("You said: more").waitFor();
        await page.waitForFunction(() => document.querySelectorAll("rag-tabbar .tab").length === 2);
        await holds(() => running().filter((l) => !l.includes("closing")).length === 1);
        await ask("and more");
        await agent.getByText("You said: and more").waitFor();
    });

    await t.test("the address has it after its folder, and finds the others there", async () => {
        const within = page.locator("rag-navbar .within"), rows = page.locator("#offered .choice");
        assert.equal(await within.innerText(), "Fix this");
        assert.equal(await page.getByLabel("Address").inputValue(), "~/project");
        await within.click();
        await rows.filter({hasText: "New conversation"}).click();
        // One that's empty goes there itself; but not to one that's open.
        await page.waitForFunction(() => document.querySelector("rag-navbar .within")?.textContent === "New conversation");
        await page.waitForFunction(() => document.querySelectorAll("rag-tabbar .tab").length === 3);
        await ask("Another");
        await agent.getByText("You said: Another").waitFor();
        await idle();
        await page.locator("rag-navbar .rest").click();
        assert.equal(await page.evaluate(() => String(getSelection())), "~/project", "the rest of the box is the folder's");
        await page.keyboard.type("fix");
        await rows.filter({hasText: "Fix this"}).waitFor();
        await page.keyboard.press("Enter");
        await page.waitForFunction(() => document.querySelector("rag-navbar .within")?.textContent === "Fix this");
        assert.equal(await page.locator("rag-tabbar .tab").count(), 3);
        // Closed, it's opened again from the list, in a tab of its own.
        await page.locator("rag-tabbar .tab", {hasText: "Another"}).click();
        await page.locator("rag-tabbar .tab.front", {hasText: "Another"}).locator(".close").click();
        await page.locator("rag-tabbar .tab.front", {hasText: "Fix this"}).waitFor();
        await within.click();
        await page.keyboard.type("anoth");
        await rows.filter({hasText: "Another"}).waitFor();
        await page.keyboard.press("Enter");
        await agent.getByText("You said: Another").waitFor();
        await page.setViewportSize({width: 430, height: 300});
        assert.ok(await page.evaluate(() => {
            const right = (/** @type {string} */ s) => /** @type {Element} */ (document.querySelector(s)).getBoundingClientRect().right;
            return right("rag-navbar .chevron") <= right("rag-navbar .address");
        }), "it fits a narrow window");
        await page.setViewportSize({width: 900, height: 300});
        await page.locator("rag-tabbar .tab.front", {hasText: "Another"}).locator(".close").click();
        await page.locator("rag-tabbar .tab.front", {hasText: "Fix this"}).waitFor();
    });

    await t.test("closed, it ends, if nobody comes back to it soon", async () => {
        await page.locator("rag-tabbar .tab.front .close").click();
        await holds(() => running().every((l) => l.includes("closing")));
        await page.getByRole("button", {name: "Reopen"}).click();
        await agent.getByText("You said: and more").waitFor();
        await holds(() => running().filter((l) => l.includes("attached")).length === 1);
    });
});

test("a conversation's tab, closed, ends it, though it's the last and windows keep their sessions", {skip}, async () => {
    const {url, env} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"], keepSessions: "always"}});
    const w = await openWindow(url, "gnome");
    const {page} = w;
    await w.menu("New Agent Tab");
    const c = conversation(page);
    await c.ask("hello");
    await c.agent.getByText("You said: hello").waitFor();
    const shell = page.locator("rag-tabbar .tab").first();
    await shell.hover(); // or its × isn't shown
    await shell.locator(".close").click();
    await page.keyboard.press("Control+w");
    await w.asks("close");
    await page.close();
    await holds(() => sessions(env).some((l) => l.includes(" agent ") && l.includes("closing")));
});

test("what's said and asked of it", {skip}, async (t) => {
    const {url, dir} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    mkdirSync(join(dir, ".git"));
    writeFileSync(join(dir, ".git/HEAD"), "ref: refs/heads/main\n");
    const w = await openWindow(url);
    const {agent, input, last, ask, idle} = conversation(w.page);
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();

    await t.test("draws its Markdown, and no HTML in it", async () => {
        await ask("Explain this");
        await agent.locator(".words pre").waitFor();
        await idle();
        assert.match(await last.locator(".words").innerText(), /It says no in cache\.go, as <b>it<\/b> should\. Try:/);
        assert.equal(await last.locator(".words b").count(), 0);
        assert.equal(await last.locator(".words a").getAttribute("href"), "https://example.com/");
    });

    await t.test("is stopped, which refuses what it asked", async () => {
        await ask("edit");
        await agent.locator(".asks").waitFor();
        await input.press("Escape");
        await agent.getByText("Answered cancelled, in ask.").waitFor();
        await idle();
    });

    await t.test("is told its mode", async () => {
        await w.page.getByRole("button", {name: "Mode: Ask first"}).click();
        await w.page.getByRole("menuitemradio", {name: "Auto"}).click();
        await w.page.getByRole("button", {name: "Mode: Auto"}).waitFor();
        assert.match(await w.page.locator("rag-navbar .states").innerText(), /^main\s+Auto$/);
        await ask("edit");
        await agent.getByRole("button", {name: "Deny"}).click();
        await agent.getByText("Answered no, in auto.").waitFor();
    });

    await t.test("says when it ends, and starts again where it was", async () => {
        await ask("exit");
        await agent.getByText("exit status 3").waitFor();
        await agent.getByRole("button", {name: "Try again"}).click();
        await agent.locator(".problem").waitFor({state: "detached"});
        await agent.getByText("Answered no, in auto.").waitFor();
        await ask("Explain this");
        await last.locator(".words", {hasText: "It says no"}).waitFor();
    });
});

test("what it asks of the user", {skip}, async (t) => {
    const {url} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {agent, input, last, ask, idle} = conversation(w.page);
    const asks = agent.locator(".asks");
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();
    /** What the agent was answered. */
    const answered = async () => {
        await idle();
        return last.locator(":scope > .words").innerText();
    };

    await t.test("is answered by a click, if it's one choice", async () => {
        await ask("Which way?");
        assert.equal(await asks.locator(".message").innerText(), "Should Len count entries that have expired?");
        await asks.getByRole("button", {name: "No, only what Get would return"}).click();
        assert.equal(await answered(), 'accept: {"question_0":"No, only what Get would return"}');
        await last.locator(".fold").click();
        assert.equal(await last.locator(".unfolded").innerText(), "Should Len count entries that have expired?: No, only what Get would return");
    });

    await t.test("or in the user's own words, or not", async () => {
        await ask("Which way?");
        await asks.waitFor();
        assert.equal(await input.getAttribute("placeholder"), "Or answer in your own words");
        await ask("Only in the log");
        assert.equal(await answered(), 'accept: {"question_0_custom":"Only in the log"}');
        await ask("Which way?");
        await asks.getByRole("button", {name: "Skip"}).click();
        assert.equal(await answered(), "decline: undefined");
        await ask("Which way?");
        await asks.waitFor();
        await input.press("Escape");
        assert.equal(await answered(), "cancel: undefined");
    });

    await t.test("or by a form, if it's more, which has what's needed", async () => {
        await ask("Ask me everything");
        const answer = asks.getByRole("button", {name: "Answer", exact: true});
        await answer.click(); // it needs a database
        await asks.getByLabel("SQLite").check();
        await asks.getByLabel("Linux").check();
        await asks.getByLabel("Windows").check();
        await asks.getByLabel("How many tries?").fill("5");
        await answer.click();
        assert.equal(await answered(), 'accept: {"db":"SQLite","on":["Linux","Windows"],"tries":5,"sure":false}');
    });

    await t.test("and what it plans is shown as it goes", async () => {
        await ask("wait");
        const working = agent.locator(".working .what");
        await working.filter({hasText: "Step 2 of 3: Make Len agree"}).click();
        assert.deepEqual(await agent.locator(".plan li").allInnerTexts(), ["Read it", "Make Len agree", "Test it"]);
        await agent.getByRole("button", {name: "Stop"}).click();
        await idle();
        assert.equal(await agent.locator(".plan, .working").count(), 0);
    });
});

test("how it works is chosen, and what it takes", {skip}, async (t) => {
    const {url} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {page} = w;
    const {agent, input, last, ask, idle} = conversation(page);
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();

    await t.test("its model, and what goes with that", async () => {
        const chosen = () => agent.locator(".states select").evaluateAll((all) => all.map((s) => /** @type {HTMLSelectElement} */ (s).selectedOptions[0].text));
        assert.deepEqual(await chosen(), ["Big", "High"]);
        await agent.getByLabel("Effort").selectOption("Low");
        await ask("Think first");
        await agent.getByText("By big, at low.").waitFor();
        await agent.getByLabel("Model").selectOption("Small");
        await agent.getByLabel("Effort").waitFor({state: "detached"});
        assert.deepEqual(await chosen(), ["Small"]);
        assert.ok(await input.evaluate((el) => el === document.activeElement));
        // From its list, as the platform's menus are.
        await agent.getByLabel("Model").click();
        await page.getByRole("menuitemradio", {name: "Big"}).click();
        await agent.getByLabel("Effort").waitFor();
        assert.deepEqual(await chosen(), ["Big", "Low"]);
        assert.ok(await input.evaluate((el) => el === document.activeElement));
    });

    await t.test("how full its memory is, from half full", async () => {
        const full = agent.locator(".states").getByText("%");
        await ask("Read it all");
        await agent.getByText("Not half full.").waitFor();
        assert.equal(await full.count(), 0);
        await ask("Read more");
        await full.waitFor();
        assert.deepEqual([await full.innerText(), await full.getAttribute("title")], ["86%", "Context: 172K of 200K tokens"]);
        await idle();
        await ask("Think first");
        await idle();
    });

    await t.test("what it thought is folded", async () => {
        await last.locator(".fold", {hasText: "Thought"}).click();
        assert.equal(await last.locator(".thought li").innerText(), "it's stale");
    });

    await t.test("its commands are listed as one is typed", async () => {
        const names = () => agent.locator(".offered .text").allInnerTexts().then((all) => all.map((t) => t.split("\n")[0]));
        await input.pressSequentially("/");
        await agent.locator(".offered").waitFor();
        assert.deepEqual(await names(), ["/compact", "/context", "/review"]);
        await input.press("Escape");
        await agent.locator(".offered").waitFor({state: "detached"});
        await input.pressSequentially("co");
        assert.deepEqual(await names(), ["/compact", "/context"]);
        await input.press("Enter"); // something may go with it
        assert.equal(await input.inputValue(), "/compact ");
        assert.equal(await agent.locator(".offered").count(), 0);
        await input.fill("/co");
        await input.press("ArrowDown");
        await input.press("Enter");
        await agent.getByText("12% is used.").waitFor();
        assert.equal(await last.locator(".question").innerText(), "/context");
        assert.equal(await input.inputValue(), "");
    });

    await t.test("a page it needs opened is the user's to open", async () => {
        await ask("Sign in");
        const asks = agent.locator(".asks");
        assert.equal(await asks.locator(".address").innerText(), "https://example.com/authorize?client=1");
        await asks.getByRole("button", {name: "Open page"}).click();
        await last.getByText('Page: {"action":"accept"}').waitFor();
        assert.deepEqual(await w.asked("open:"), ["open:https://example.com/authorize?client=1"]);
    });

    await t.test("a question from elsewhere is shown as it comes", async () => {
        await ask("While I'm out");
        await last.getByText("Those too.").waitFor();
        assert.deepEqual(await agent.locator(".turn .question").allInnerTexts().then((all) => all.slice(-2)), ["While I'm out", "And the docs?"]);
        await agent.getByRole("button", {name: "Stop"}).click();
        await agent.locator(".working").waitFor({state: "detached"});
    });

    await t.test("text is found in it", async () => {
        await page.keyboard.press("Control+f");
        const find = agent.getByRole("textbox", {name: "Find in conversation"});
        await find.fill("used");
        await agent.getByText("1 of 1").waitFor();
        await find.fill("o");
        const status = agent.locator(".find-status");
        const at = async () => (await status.innerText()).split(" of ").map(Number);
        const [first, n] = await at();
        await find.press("Enter");
        assert.deepEqual(await at(), [first % n + 1, n]);
        await find.press("Shift+Enter");
        assert.deepEqual(await at(), [first, n]);
        assert.ok(await page.evaluate(() => CSS.highlights.has("find-current")));
        await find.press("Escape");
        await find.waitFor({state: "detached"});
        assert.ok(await input.evaluate((el) => el === document.activeElement));
        assert.ok(!await page.evaluate(() => CSS.highlights.has("find")));
    });
});

test("files go with a question", {skip}, async (t) => {
    const {url} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {page} = w;
    const {agent, input, last, ask, idle} = conversation(page);
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();
    const files = agent.locator(".current .file .name");
    const panel = page.locator("rag-panel");
    /** @param {string} type @param {{text?: string, files?: {name: string, type: string, text: string}[]}} what @param {string} [at] */
    const gives = (type, what, at = "rag-agent textarea") => page.locator(at).evaluate((el, {type, what}) => {
        const data = new DataTransfer();
        if (what.text) data.setData("text/plain", what.text);
        for (const {name, type, text} of what.files ?? []) data.items.add(new File([text], name, {type}));
        const init = {bubbles: true, cancelable: true};
        el.dispatchEvent(type === "paste" ? new ClipboardEvent(type, {...init, clipboardData: data}) : new DragEvent(type, {...init, dataTransfer: data}));
    }, {type, what});
    const long = Array.from({length: 100}, (_, i) => `line ${i + 1}`).join("\n");

    await t.test("a long paste is one, and a short one isn't", async () => {
        await gives("paste", {text: "short\nenough"});
        assert.equal(await files.count(), 0);
        await gives("paste", {text: long});
        await gives("paste", {text: long});
        assert.deepEqual(await files.allInnerTexts(), ["Pasted text", "Pasted text 2"]);
        assert.equal(await agent.locator(".current .file small").first().innerText(), "100 lines");
        await agent.getByRole("button", {name: "Remove Pasted text 2"}).click();
        assert.deepEqual(await files.allInnerTexts(), ["Pasted text"]);
        assert.ok(await input.evaluate((el) => el === document.activeElement));
    });

    await t.test("chosen, dropped or pasted, as text or pictures, but nothing else", async () => {
        const big = await page.evaluate(() => { // more than models take
            const canvas = Object.assign(document.createElement("canvas"), {width: 4000, height: 1000});
            return canvas.toDataURL().split(",")[1];
        });
        await agent.locator("input[type=file]").setInputFiles([
            {name: "wide.png", mimeType: "image/png", buffer: Buffer.from(big, "base64")},
            {name: "a.zip", mimeType: "application/zip", buffer: Buffer.from([80, 75, 3, 4, 0, 255])},
        ]);
        await page.getByText("a.zip isn’t text or a picture").waitFor();
        await gives("drop", {files: [{name: "main.go", type: "", text: "package main\n"}]}, "rag-agent .cells");
        await files.nth(2).waitFor();
        assert.deepEqual(await files.allInnerTexts(), ["Pasted text", "wide.png", "main.go"]);
        assert.deepEqual(await agent.locator(".current img").evaluate((el) => [/** @type {HTMLImageElement} */ (el).naturalWidth, /** @type {HTMLImageElement} */ (el).naturalHeight]), [2000, 500]);
    });

    await t.test("get to the agent, and can be looked at", async () => {
        await ask("What’s this?");
        await agent.getByText("with console:file/Pasted%20text (791), with image/png, with console:file/main.go (13)").waitFor();
        await idle();
        assert.equal(await files.count(), 0);
        await last.locator(".asked").getByRole("button", {name: "main.go"}).click();
        await panel.locator(".cm-line", {hasText: "package main"}).waitFor();
        await last.locator(".asked").getByRole("button", {name: "wide.png"}).click();
        await panel.locator(".picture img").waitFor();
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        assert.equal(await panel.count(), 0);
    });

    await t.test("are there again later, without a word too", async () => {
        await gives("paste", {text: long});
        await input.press("Enter");
        await agent.getByText("You said: nothing, with").waitFor();
        await idle();
        await page.reload();
        await page.locator("rag-tabbar .tab", {hasText: "What’s this?"}).click();
        await agent.locator(".turn").nth(1).waitFor();
        assert.deepEqual(await agent.locator(".asked .question").allInnerTexts(), ["What’s this?"]);
        assert.deepEqual((await agent.locator(".asked .file .name").allInnerTexts()).toSorted(), ["Pasted text", "Pasted text", "Picture", "main.go"]);
    });
});

test("files the agent names open, as a console's do", {skip}, async () => {
    const {url, home} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {page} = w;
    const {agent, last, ask, idle} = conversation(page);
    const panel = page.locator("rag-panel");
    const line = panel.locator(".cm-activeLine");
    const dir = join(home, "project", "deep");
    mkdirSync(dir, {recursive: true});
    writeFileSync(join(dir, "cache.go"), "one\ntwo\nthree\n");
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();
    await ask("Where is it?");
    await idle();
    // One without its folder is the one it has read.
    assert.deepEqual(await last.locator(".words a").evaluateAll((all) => all.map((a) => [a.textContent, a.title.replace(/.*\/project\//, "")])),
        [["cache.go", "deep/cache.go"], ["its end", "deep/cache.go:3"], ["cache.go:2", "deep/cache.go:2"], ["deep/none.go", "deep/none.go"]]);
    for (const [name, text] of [["cache.go", "one"], ["its end", "three"], ["cache.go:2", "two"]]) {
        await last.locator(".words").getByRole("link", {name, exact: true}).click();
        await line.getByText(text, {exact: true}).waitFor();
    }
    await last.getByRole("link", {name: "deep/none.go"}).click();
    await panel.getByText(/there's no .*none\.go/).waitFor();
    // A picture by that name, by the time it's asked for.
    writeFileSync(join(dir, "none.go"), Buffer.from(PIXEL, "base64"));
    await last.getByRole("link", {name: "deep/none.go"}).click();
    await page.waitForFunction(() => /** @type {HTMLImageElement | null} */ (document.querySelector("rag-file img"))?.naturalWidth === 1);
    // By what it did, too, and what that said.
    await last.locator(".fold").click();
    assert.equal(await last.locator(".unfolded .did a").count(), 1);
    await last.getByRole("link", {name: "deep/cache.go:2:1"}).click();
    await line.getByText("two", {exact: true}).waitFor();
    // The agent goes on, none the wiser.
    await ask("Explain this");
    await agent.getByText("It says").waitFor();
});

test("pictures the agent has are shown, and open beside it", {skip}, async () => {
    const {url} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {page} = w;
    const {agent, last, ask, idle} = conversation(page);
    /** @type {string[]} */
    const fetched = [];
    page.on("request", (r) => fetched.push(r.url()));
    const names = () => last.locator(".pictures button").evaluateAll((all) => all.map((b) => b.title));
    const seen = async () => {
        // By what it did, what's of it stays in sight as it's folded; then what it says.
        await last.locator(".fold + .pictures").waitFor();
        assert.deepEqual(await names(), ["shot.png", "Take a screenshot", "Picture"]);
        assert.ok(await last.locator(".pictures img").evaluateAll((all) => all.every((i) => /** @type {HTMLImageElement} */ (i).naturalWidth === 1)));
    };
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();
    await ask("Draw it");
    await idle();
    await seen();
    await last.locator(".fold").click();
    assert.equal(await last.locator(".fold + .pictures").count(), 0);
    assert.equal(await last.locator(".unfolded .pictures").count(), 2);
    await last.getByRole("button", {name: "shot.png"}).click();
    await page.locator("rag-panel .picture img[alt='shot.png']").waitFor();
    // One on the web is only linked.
    assert.equal(await last.getByRole("link", {name: "Elsewhere"}).getAttribute("href"), "https://example.com/a.png");
    assert.deepEqual(fetched.filter((u) => u.includes("example.com")), []);
    await page.reload();
    await page.locator("rag-tabbar .tab", {hasText: "Draw it"}).click();
    await seen();
});

test("what it changed is reviewed beside it", {skip}, async () => {
    const {url} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {agent, last, ask, idle} = conversation(w.page);
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();
    await ask("Fix this");
    await agent.getByRole("button", {name: "Allow", exact: true}).click();
    await idle();
    await last.getByRole("button", {name: "Review"}).click();
    const edits = w.page.locator("rag-panel rag-edits");
    assert.match(await edits.locator("h3").innerText(), /^cache\/cache\.go\s*\+4 −1$/);
    assert.equal(await edits.locator(".removed").innerText(), "\treturn e.value, ok");
});

test("an agent that isn't there, or that one isn't signed in to", {skip, concurrency: true}, async (t) => {
    const says = async (/** @type {Parameters<typeof startServer>[0]} */ options, /** @type {string} */ text) => {
        const w = await openWindow((await startServer({...options, settings: {experiments: ["agents"]}})).url);
        await w.menu("New agent tab");
        await w.page.locator("rag-agent").getByText(text).waitFor();
    };
    await t.test("not there", () => says({args: ["-agent", "no-such-agent --acp"]}, "Couldn’t find no-such-agent on this host"));
    await t.test("not signed in", () => says({args: ["-agent", fake], env: {SIGNED_OUT: "1"}}, "The agent isn’t signed in."));
});

test("a long question is all there, and a line of it once it's scrolled past", {skip}, async () => {
    const {url} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {page} = w;
    const {agent, input, ask, idle} = conversation(page);
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();
    const lines = Array.from({length: 40}, (_, i) => `${i + 1}. Look at this, too`);
    await input.fill(lines.join("\n"));
    await input.press("Enter");
    await agent.getByText("You said: 1. Look").waitFor();
    await idle();
    await ask("Test everything"); // which goes on, till it's stopped
    await agent.locator(".working", {hasText: "go vet"}).waitFor();
    const turn = agent.locator(".turn", {hasText: "40. Look"});
    const {cells, full, body} = await turn.evaluate((el) => {
        const cells = /** @type {HTMLElement} */ (el.closest(".cells"));
        const input = /** @type {HTMLElement} */ (el.querySelector(".asked"));
        cells.scrollTop = 0; // where it isn't stuck
        input.classList.remove("stuck");
        return {cells: cells.getBoundingClientRect().top, full: Math.round(input.getBoundingClientRect().bottom - el.getBoundingClientRect().top), body: el.getBoundingClientRect().height};
    });
    /** Scrolls so far into it; how much of the question shows, and whether as a line. @param {number} by */
    const at = async (by) => {
        await turn.evaluate((el, by) => {
            const cells = /** @type {HTMLElement} */ (el.closest(".cells"));
            cells.scrollTop += el.getBoundingClientRect().top - cells.getBoundingClientRect().top + by;
        }, by);
        await page.waitForTimeout(50);
        const {bottom, stuck, height} = await turn.evaluate((el) => {
            const input = /** @type {HTMLElement} */ (el.querySelector(".asked"));
            return {bottom: input.getBoundingClientRect().bottom, stuck: input.classList.contains("stuck"), height: el.getBoundingClientRect().height};
        });
        assert.ok(Math.abs(height - body) < 1, `nothing moves: ${height}, ${body}`);
        return {shows: Math.round(bottom - cells), stuck};
    };
    assert.ok(full > 800);
    assert.deepEqual(await at(0), {shows: full, stuck: false});
    assert.deepEqual(await at(300), {shows: full - 300, stuck: false});
    const past = await at(full - 10);
    assert.ok(past.stuck && past.shows < 40, JSON.stringify(past));
    await page.close();
});

test("the prompt is at the start, and then a quarter up from the end, as a shell's is", {skip}, async () => {
    const {url} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents"]}});
    const w = await openWindow(url);
    const {agent, ask, idle} = conversation(w.page);
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();
    const at = () => agent.locator(".cell.current").evaluate((el) => {
        const {top, bottom, height} = /** @type {HTMLElement} */ (el.closest(".cells")).getBoundingClientRect(), prompt = el.getBoundingClientRect();
        return {above: prompt.top - top, below: (bottom - prompt.top) / height};
    });
    assert.ok((await at()).above < 5);
    for (const text of ["hello", "Fix this"]) await ask(text);
    await agent.locator(".asks").getByRole("button", {name: "Allow", exact: true}).click();
    await idle();
    await agent.locator(".fold").click();
    await w.press("Control+l");
    const {below} = await at();
    assert.ok(Math.abs(below - 0.25) < 0.01, `${below}`);
    await agent.locator(".cells").evaluate((el) => el.scrollTop = 0);
    assert.ok((await at()).below < 0.1, "scrolled back, it stays in view, at the bottom");
});

test("reads the shell beside it", {skip}, async (t) => {
    const {url} = await startServer({args: ["-agent", fake], settings: {experiments: ["agents", "layout"]}});
    const w = await openWindow(url);
    const {page} = w;
    await page.setViewportSize({width: 1100, height: 640});
    await w.run("echo from the shell");
    const {agent, last, ask} = conversation(page);
    await w.menu("New agent tab");
    await agent.getByLabel("Model").waitFor();
    const reads = agent.locator(".cell.current .reads");
    const files = last.locator(".asked .file");

    await t.test("but not one that's behind it", async () => {
        assert.equal(await reads.count(), 0);
        await ask("What did I run?");
        await last.locator(".words", {hasText: /I can’t see/}).waitFor();
        assert.equal(await files.count(), 0);
    });

    await t.test("once it's in the other pane, which it says", async () => {
        const main = /** @type {{x: number, y: number, width: number, height: number}} */ (await page.locator("main").boundingBox());
        const tab = /** @type {{x: number, y: number, width: number, height: number}} */ (await page.locator("rag-tabbar .tab.front").boundingBox());
        await page.mouse.move(tab.x + 40, tab.y + tab.height / 2);
        await page.mouse.down();
        await page.mouse.move(main.x + main.width - 60, main.y + main.height / 2, {steps: 6});
        await page.mouse.up();
        await reads.waitFor();
        assert.equal(await reads.innerText(), "bash in ~/project");
        await ask("What did I run?");
        await last.locator(".words", {hasText: /COMMAND[^]*echo from the shell/}).waitFor();
        assert.equal(await files.innerText(), "bash in ~/project");
    });

    await t.test("told once, it sees what's run since", async () => {
        await page.locator(".tab-page:not(.behind) rag-console .current .cm-content").click();
        await page.keyboard.type("echo and more");
        await page.keyboard.press("Enter");
        await page.locator("rag-console .cell.stdout", {hasText: "and more"}).waitFor();
        await ask("What did I run?");
        await last.locator(".words", {hasText: /echo and more/}).waitFor();
        assert.equal(await files.count(), 0);
        assert.equal(await reads.getByRole("button", {name: /Remove/}).count(), 0, "it knows now");
        if (process.env.SHOTS) await page.screenshot({path: join(process.env.SHOTS, "beside.png")});
    });

    await t.test("unless the user would rather not", async () => {
        await w.menu("New agent tab");
        await agent.getByLabel("Model").waitFor();
        await reads.getByRole("button", {name: "Remove bash in ~/project"}).click();
        await reads.waitFor({state: "detached"});
        await ask("What did I run?");
        await last.locator(".words", {hasText: /I can’t see/}).waitFor();
    });
});
