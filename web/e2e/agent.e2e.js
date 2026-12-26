// Conversations with a coding agent, in a tab and beside the shell: a fake one
// (fake-agent.js), in its place.
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {startServer, openWindow, skip} from "./harness.js";

const fake = `${process.execPath} ${new URL("fake-agent.js", import.meta.url).pathname}`;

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
        shown: () => agent.locator(".turn").last().locator(":scope > .cell.input .question, :scope > .fold, :scope > .cell .words, :scope > .cell.info, :scope > .does > .input > .body").allInnerTexts(),
    };
}

test("a conversation in a tab", {skip}, async (t) => {
    const {url, home} = await startServer({args: ["-agent", fake]});
    const w = await openWindow(url);
    const {page} = w;
    const c = conversation(page);
    const {agent, input, last, ask, idle, shown} = c;
    const front = page.locator("rag-tabs .tab.front");

    await t.test("starts in the shell's folder, to be asked something", async () => {
        await w.menu("New agent tab");
        await agent.getByLabel("Mode").waitFor();
        assert.equal(await front.innerText(), "New conversation - Fake");
        assert.ok(await input.evaluate((el) => el === document.activeElement));
        assert.equal(await page.getByLabel("Address").inputValue(), "~/project");
        assert.equal(await agent.locator(".recent").count(), 0);
    });

    await t.test("shows what it does as it goes on", async () => {
        await ask("Fix this");
        await agent.locator(".wants").waitFor();
        assert.deepEqual(await shown(), [
            "Fix this", "Read 2 files", "Get never compares an entry’s expiry with the time.",
            "Edit cache/cache.go", "go test ./cache", "git push origin fix-expiry",
        ]);
        assert.deepEqual(await last.locator(".diff > :not(.same)").allInnerTexts(), [
            "\treturn e.value, ok", "\tif !ok || c.now().After(e.expires) {", "\t\treturn nil, false", "\t}", "\treturn e.value, true",
        ]);
        assert.match(await last.locator(".does", {hasText: "go test"}).innerText(), /ok\s+example\/cache\s+0\.004s/);
    });

    await t.test("has what needs allowing allowed, in its own words, and not by Enter", async () => {
        await input.press("Enter");
        const wants = agent.locator(".wants");
        assert.equal(await wants.locator("span").innerText(), "Fake asks to run this");
        assert.deepEqual(await wants.getByRole("button").allInnerTexts(), ["Allow", "Always Allow", "Deny"]);
        assert.equal(await front.locator(".state.asking").count(), 1);
        await wants.getByRole("button", {name: "Allow", exact: true}).click();
        await idle();
        assert.ok(await input.evaluate((el) => el === document.activeElement));
    });

    await t.test("folds what it did, once it's done, over the answer", async () => {
        const answer = "Expired entries are no longer returned, and TestExpire passes. I’ve pushed it as fix-expiry.";
        assert.deepEqual(await shown(), ["Fix this", "Read 2 files, edited 1, ran 2 commands", answer]);
        assert.equal(await front.innerText(), "Fix this - Fake");
        await last.locator(".fold").click();
        assert.deepEqual(await last.locator(".unfolded .does > .input > .body").allInnerTexts(), ["Edit cache/cache.go", "go test ./cache", "git push origin fix-expiry"]);
        assert.match(await last.locator(".does", {hasText: "git push"}).innerText(), /\[new branch\]/);
        await last.locator(".fold").click();
        assert.equal(await last.locator(".unfolded").count(), 0);
    });

    await t.test("shows the end of a command's output, and the rest if it's asked to", async () => {
        await ask("Test everything");
        const test = last.locator(".does", {hasText: "go test"});
        await last.locator(".does", {hasText: "go vet"}).waitFor();
        assert.equal(await test.locator(".more").innerText(), "33 more lines above");
        assert.match(await test.innerText(), /example\/p39.*\s*FAIL/);
        assert.equal(await test.locator(".exit").innerText(), "Failed");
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
        await agent.locator(".wants").waitFor();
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
            const {left, top} = cells.getBoundingClientRect();
            return document.elementFromPoint(left + 60, top + 10)?.closest(".turn")?.querySelector(".question")?.textContent === text;
        }, text);
        for (let i = 0; i < 4; i++) await page.keyboard.press("Control+ArrowUp");
        await top("Fix this");
        await page.keyboard.press("Control+ArrowDown");
        await top("Test everything");
    });

    await t.test("is there again after a reload", async () => {
        const before = await agent.locator(".turn .question").allInnerTexts();
        await page.reload();
        await page.locator("rag-tabs .tab", {hasText: "Fix this"}).click();
        await agent.locator(".turn").nth(3).waitFor();
        assert.deepEqual(await agent.locator(".turn .question").allInnerTexts(), before);
    });

    await t.test("can be found again, and gone on with", async () => {
        await page.locator("rag-tabs .tab.front .close").click();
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
        await page.locator("rag-tabs .tab", {hasText: "Fix this"}).click();
        await agent.locator(".question", {hasText: "from a terminal"}).waitFor();
    });

    await t.test("begins in another folder, if one's gone to first", async () => {
        await w.menu("New agent tab");
        await agent.locator(".recent").waitFor();
        await page.getByLabel("Address").fill("~");
        await page.keyboard.press("Enter");
        await agent.locator(".recent").waitFor({state: "detached"});
        await page.waitForFunction(() => /** @type {HTMLInputElement} */ (document.querySelector("rag-nav input")).value === "~");
        assert.equal(await page.locator("rag-tabs .tab").count(), 4);
    });
});

test("an agent beside the shell", {skip}, async (t) => {
    const {url, dir} = await startServer({args: ["-agent", fake]});
    const w = await openWindow(url);
    const {page} = w;
    const {agent, input, last, ask, idle, shown} = conversation(page);
    /** Asks about the last command, by its menu. @param {string} item */
    const askAbout = async (item) => {
        await w.front.locator(".command").last().hover();
        await w.front.getByRole("button", {name: "Ask an agent about this"}).last().click();
        await page.getByRole("menuitem", {name: item}).click();
    };

    await t.test("explains a command it's asked about, with its output", async () => {
        await w.run("echo cache.go: no; false");
        await askAbout("Ask a new agent");
        await agent.locator(".chosen", {hasText: "echo cache.go: no; false exit 1"}).waitFor();
        await input.press("Enter");
        await agent.locator(".words strong").waitFor();
        await idle();
        assert.equal(await last.locator(".cell.input .body").first().innerText(), "Explain thisecho cache.go: no; false exit 1");
        assert.equal(await agent.locator(".words pre").first().innerText(), `Run in ${dir}, with exit status 1:\n\n$ echo cache.go: no; false\ncache.go: no`);
        assert.equal((await shown())[1], "Read 1 file");
        assert.equal(await agent.locator(".chosen").count(), 0);
    });

    await t.test("draws its Markdown, and no HTML in it", async () => {
        assert.match(await agent.locator(".words").innerText(), /It says no in cache\.go, as <b>it<\/b> should\. Try:/);
        assert.equal(await agent.locator(".words b").count(), 0);
        assert.equal(await agent.locator(".words a").getAttribute("href"), "https://example.com/");
    });

    await t.test("suggests a command, which goes to the prompt and isn't run", async () => {
        await agent.getByRole("button", {name: "To prompt"}).click();
        assert.equal(await w.doc(), "echo fixed");
        assert.ok(await w.focused());
        await w.clear();
    });

    await t.test("reads what the user ran in the shell, as it's told once that it can", async () => {
        await ask("Look at my shell");
        await agent.getByText("It was ").waitFor();
        await idle();
        assert.equal((await shown())[1], "Looked in your shell, ran 1 command");
        await last.locator(".fold").click();
        assert.deepEqual(await last.locator(".unfolded > .info").allInnerTexts(), ["Looked at what you ran in your shell", "Read from your shell: echo cache.go: no; false"]);
        assert.match(await last.locator(".unfolded > .does > .input > .body").innerText(), /\/\d+ \| grep no$/); // more than reading, so all of it is there
        // The question before was from the same shell.
        assert.match(await last.locator(".unfolded .words").first().innerText(), /Knew how/);
    });

    await t.test("is stopped by its button, which refuses what it asked", async () => {
        await ask("edit");
        await agent.locator(".wants").waitFor();
        await agent.getByRole("button", {name: "Stop"}).click();
        await agent.getByText("Answered cancelled, in ask.").waitFor();
        await idle();
    });

    await t.test("is told its mode", async () => {
        await agent.getByLabel("Mode").selectOption("Auto");
        await ask("edit");
        await agent.getByRole("button", {name: "Deny"}).click();
        await agent.getByText("Answered no, in auto.").waitFor();
    });

    await t.test("keeps the conversation while its panel is closed", async () => {
        await idle();
        const said = await agent.locator(".cells").innerText();
        await input.press("Escape");
        assert.equal(await agent.count(), 0);
        await w.menu("Show agent");
        assert.equal(await agent.locator(".cells").innerText(), said);
    });

    await t.test("can be asked more, or another in a tab", async () => {
        await askAbout("Ask “Explain this”");
        await agent.locator(".chosen").waitFor();
        await agent.getByRole("button", {name: "Don’t ask about this command"}).click();
        await askAbout("Ask a new agent");
        await agent.locator(".chosen").waitFor();
        assert.equal(await page.locator("rag-tabs .tab").count(), 2);
        assert.equal(await agent.locator(".turn").count(), 0);
        await page.locator("rag-tabs .tab").first().click();
    });

    await t.test("moves to a tab, with what it was asked about", async () => {
        await agent.getByRole("button", {name: "Conversation"}).click();
        await page.getByRole("menuitem", {name: "Move to a tab"}).click();
        await agent.locator(".turn").nth(2).waitFor();
        assert.equal(await agent.locator(".subject").first().innerText(), "echo cache.go: no; false exit 1");
        assert.equal(await agent.locator(".question").first().innerText(), "Explain this");
        await page.locator("rag-tabs .tab").first().click();
        assert.equal(await agent.count(), 0);
    });

    await t.test("says when it ends, and starts again where it was", async () => {
        await w.menu("Show agent");
        await ask("hello");
        await agent.getByText("You said: hello").waitFor();
        await idle();
        await ask("exit");
        await agent.getByText("exit status 3").waitFor();
        await agent.getByRole("button", {name: "Try again"}).click();
        await agent.locator(".problem").waitFor({state: "detached"});
        await agent.getByText("You said: hello").waitFor();
        await ask("Explain this");
        await agent.locator(".words", {hasText: "It says no"}).waitFor();
    });
});

test("an agent that isn't there, or that one isn't signed in to", {skip, concurrency: true}, async (t) => {
    const says = async (/** @type {Parameters<typeof startServer>[0]} */ options, /** @type {string} */ text) => {
        const w = await openWindow((await startServer(options)).url);
        await w.menu("Show agent");
        await w.page.locator("rag-agent").getByText(text).waitFor();
    };
    await t.test("not there", () => says({args: ["-agent", "no-such-agent --acp"]}, "Couldn’t find no-such-agent on this host"));
    await t.test("not signed in", () => says({args: ["-agent", fake], env: {SIGNED_OUT: "1"}}, "The agent isn’t signed in."));
});

test("a long question is all there, and a line of it once it's scrolled past", {skip}, async () => {
    const {url} = await startServer({args: ["-agent", fake]});
    const w = await openWindow(url);
    const {page} = w;
    const {agent, input, ask, idle} = conversation(page);
    await w.menu("New agent tab");
    await agent.getByLabel("Mode").waitFor();
    const lines = Array.from({length: 40}, (_, i) => `${i + 1}. Look at this, too`);
    await input.fill(lines.join("\n"));
    await input.press("Enter");
    await agent.getByText("You said: 1. Look").waitFor();
    await idle();
    await ask("Test everything"); // which goes on, till it's stopped
    await agent.locator(".does", {hasText: "go vet"}).waitFor();
    const turn = agent.locator(".turn", {hasText: "40. Look"});
    const {cells, full, body} = await turn.evaluate((el) => {
        const cells = /** @type {HTMLElement} */ (el.closest(".cells"));
        const input = /** @type {HTMLElement} */ (el.querySelector(".cell.input"));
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
            const input = /** @type {HTMLElement} */ (el.querySelector(".cell.input"));
            return {bottom: input.getBoundingClientRect().bottom, stuck: input.classList.contains("stuck"), height: el.getBoundingClientRect().height};
        });
        assert.ok(Math.abs(height - body) < 1, `nothing moves: ${height}, ${body}`);
        return {shows: Math.round(bottom - cells), stuck};
    };
    assert.ok(full > 800);
    assert.deepEqual(await at(0), {shows: full, stuck: false});
    assert.deepEqual(await at(300), {shows: full - 300, stuck: false});
    const past = await at(full - 10);
    assert.ok(past.stuck && past.shows < 30, JSON.stringify(past));
    await page.close();
});

test("the prompt is at the start, and then a quarter up from the end, as a shell's is", {skip}, async () => {
    const {url} = await startServer({args: ["-agent", fake]});
    const w = await openWindow(url);
    const {agent, ask, idle} = conversation(w.page);
    await w.menu("New agent tab");
    await agent.getByLabel("Mode").waitFor();
    const at = () => agent.locator(".cell.current").evaluate((el) => {
        const {top, bottom, height} = /** @type {HTMLElement} */ (el.closest(".cells")).getBoundingClientRect(), prompt = el.getBoundingClientRect();
        return {above: prompt.top - top, below: (bottom - prompt.top) / height};
    });
    assert.ok((await at()).above < 5);
    for (const text of ["hello", "Fix this"]) await ask(text);
    await agent.locator(".wants").getByRole("button", {name: "Allow", exact: true}).click();
    await idle();
    await agent.locator(".fold").click();
    await w.press("Control+l");
    const {below} = await at();
    assert.ok(Math.abs(below - 0.25) < 0.01, `${below}`);
    await agent.locator(".cells").evaluate((el) => el.scrollTop = 0);
    assert.ok((await at()).below < 0.1, "scrolled back, it stays in view, at the bottom");
});
