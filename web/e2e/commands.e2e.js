// Running commands: output, errors, exit status, history, completion.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

test("commands", {skip}, async (t) => {
    const {url} = await startServer();
    const c = await open(url);

    await t.test("output and exit status", async () => {
        await c.run("echo hello");
        assert.equal(await c.lastOutput(), "hello");
        await c.run("(echo oops >&2; exit 3)");
        assert.match(await c.page.locator(".command").last().locator(".cell.stderr").innerText(), /oops/);
        assert.equal(await c.page.locator(".command").last().locator(".exit.failed").innerText(), "3");
        // Its › is red; the output isn't marked.
        const gutter = (i) => c.page.locator(".command").nth(i).locator(".cell.input > .gutter")
            .evaluate((el) => getComputedStyle(el).color);
        const n = await c.page.locator(".command").count();
        assert.notEqual(await gutter(n - 1), await gutter(n - 2));
        assert.match(await c.page.locator(".command").last().getAttribute("class"), /\bfailed\b/);
    });

    await t.test("Up recalls history, starting with what's typed", async () => {
        await c.run("echo first");
        await c.run("printf second");
        await c.prompt.click();
        await c.press("ArrowUp");
        assert.equal(await c.doc(), "printf second");
        await c.press("Control+a");
        await c.page.keyboard.type("echo f");
        await c.press("ArrowUp");
        assert.equal(await c.doc(), "echo first");
        await c.press("Escape");
        await c.eval((el) => el.prompt.dispatch({changes: {from: 0, to: el.prompt.state.doc.length}}));
    });

    await t.test("Tab completes directories with a slash", async () => {
        await c.run("mkdir -p 'some dir' && touch afile");
        await c.prompt.click();
        await c.page.keyboard.type("cd so");
        await c.press("Tab");
        await c.page.waitForFunction(() => document.querySelector("rag-console").prompt.state.doc.toString() !== "cd so");
        assert.equal(await c.doc(), "cd some\\ dir/");
        await c.eval((el) => el.prompt.dispatch({changes: {from: 0, to: el.prompt.state.doc.length}}));
    });

    await t.test("Ctrl-C interrupts", async () => {
        await c.run("sleep 30", {wait: false});
        await c.page.waitForTimeout(300);
        await c.press("Control+c");
        await c.idle();
        assert.equal(await c.page.locator(".command").last().locator(".cell.info").innerText(), "interrupted");
        // Not a failure: no red ›.
        assert.match(await c.page.locator(".command").last().getAttribute("class"), /\binterrupted\b/);
    });

    await t.test("a quick command never shows as running", async () => {
        await c.eval((el) => {
            window.flashed = false;
            new MutationObserver(() => {
                if (el.querySelector(".command.running, .cell.current.prompting")) window.flashed = true;
            }).observe(el, {subtree: true, attributes: true, childList: true});
        });
        await c.run("true");
        assert.equal(await c.page.evaluate(() => window.flashed), false);
    });

    assert.deepEqual(c.errors, []);
});
