// The agent beside the shell: a fake one (fake-agent.js), in its place.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, openWindow, skip} from "./harness.js";

const fake = `${process.execPath} ${new URL("fake-agent.js", import.meta.url).pathname}`;

test("an agent", {skip}, async (t) => {
    const {url, dir} = await startServer({args: ["-agent", fake]});
    const w = await openWindow(url);
    const {page} = w;
    const agent = page.locator("rag-agent");
    const input = agent.getByLabel("Ask the agent");
    const idle = () => agent.locator(".busy").waitFor({state: "detached"});
    const ask = async (text) => {
        await input.fill(text);
        await input.press("Enter");
    };

    await t.test("explains a command it's asked about, with its output", async () => {
        await w.run("echo cache.go: no; false");
        await w.front.locator(".command").last().hover();
        await w.front.getByRole("button", {name: "Ask the agent about this"}).last().click();
        await agent.locator(".chosen", {hasText: "echo cache.go: no; false"}).waitFor();
        await input.press("Enter");
        await agent.locator(".said strong").waitFor();
        await idle();
        assert.equal(await agent.locator(".asked").innerText(), "echo cache.go: no; false\nExplain this");
        assert.equal(await agent.locator(".said pre").first().innerText(), `Run in ${dir}, with exit status 1:\n\n$ echo cache.go: no; false\ncache.go: no`);
        assert.deepEqual(await agent.locator(".did").allInnerTexts(), ["Read cache.go"]);
        assert.equal(await agent.locator(".chosen").count(), 0);
    });

    await t.test("draws its Markdown, and no HTML in it", async () => {
        assert.match(await agent.locator(".said").innerText(), /It says no in cache\.go, as <b>it<\/b> should\. Try:/);
        assert.equal(await agent.locator(".said b").count(), 0);
        assert.equal(await agent.locator(".said a").getAttribute("href"), "https://example.com/");
    });

    await t.test("suggests a command, which goes to the prompt and isn't run", async () => {
        await agent.getByRole("button", {name: "To prompt"}).click();
        assert.equal(await w.doc(), "echo fixed");
        assert.ok(await w.focused());
        assert.equal(await w.last.locator(".input, .body").first().innerText(), "echo cache.go: no; false");
        await w.clear();
    });

    await t.test("asks before it does what needs allowing, and shows it", async () => {
        await ask("edit");
        const wants = agent.locator(".wants");
        await wants.waitFor();
        assert.equal(await wants.locator(".what").innerText(), "Edit cache.go");
        assert.equal(await wants.locator("pre").innerText(), "cache.go\n-a\n+b");
        await wants.getByRole("button", {name: "Allow"}).click();
        await agent.getByText("Answered yes, in ask.").waitFor();
        assert.equal(await wants.count(), 0);
    });

    await t.test("is stopped by Esc, which refuses what it asked", async () => {
        await ask("wait");
        await agent.getByText("Looking").waitFor();
        await input.press("Escape");
        await agent.getByText("Stopped").waitFor();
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
        await agent.getByText("Edit cache.go (failed)").last().waitFor();
    });

    await t.test("keeps the conversation while its panel is closed, until another", async () => {
        const said = await agent.locator(".log").innerText();
        await input.press("Escape");
        assert.equal(await agent.count(), 0);
        await w.menu("Show agent");
        assert.equal(await agent.locator(".log").innerText(), said);
        await agent.getByRole("button", {name: "New"}).click();
        assert.equal(await agent.locator(".log").innerText(), "");
    });

    await t.test("says when it ends, and starts again", async () => {
        await ask("exit");
        await agent.getByText("exit status 3").waitFor();
        await agent.getByRole("button", {name: "Try again"}).click();
        await ask("Explain this");
        await agent.locator(".said").waitFor();
    });
});

test("an agent that isn't there, or that one isn't signed in to", {skip, concurrency: true}, async (t) => {
    const says = async (/** @type {Parameters<typeof startServer>[0]} */ options, /** @type {string} */ text) => {
        const w = await openWindow((await startServer(options)).url);
        await w.menu("Show agent");
        await w.page.locator("rag-agent").getByText(text).waitFor();
    };
    await t.test("not there", () => says({args: ["-agent", "no-such-agent --acp"]}, "There’s no no-such-agent on this host."));
    await t.test("not signed in", () => says({args: ["-agent", fake], env: {SIGNED_OUT: "1"}}, "The agent isn’t signed in."));
});
