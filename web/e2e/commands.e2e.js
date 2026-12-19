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

    await t.test("a long output shows lines near the view, loading others as they're scrolled to", async () => {
        const seq = (n) => Array.from({length: n}, (_, i) => i + 1).join("\n");
        const cmd = c.page.locator(".command").last();
        await c.run("printf 'x\\033[1;31m'; seq 15000"); // red from the start
        const blocks = cmd.locator(".cell.stdout .block");
        const loaded = cmd.locator(".cell.stdout .block[data-loaded]");
        assert.equal(await blocks.count(), 75); // of 200 lines
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block:last-child .line:last-child")?.textContent === "15000");
        assert.ok(await loaded.count() < 20, `${await loaded.count()} loaded`);
        // Scrolled to, the first lines load, as they were; the last go.
        await blocks.first().scrollIntoViewIfNeeded();
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block")?.dataset.loaded);
        assert.equal(await blocks.first().locator(".line").first().innerText(), "x1");
        assert.equal(await blocks.first().locator(".line").count(), 200);
        const color = (span) => span.evaluate((el) => getComputedStyle(el).color);
        const red = await color(blocks.first().locator("span").first());
        await c.page.waitForFunction(() => !document.querySelector(".command:last-child .block:last-child")?.dataset.loaded);
        assert.ok(await loaded.count() < 20, `${await loaded.count()} loaded`);
        // Back at the end, the last are there again, as they were.
        await blocks.last().scrollIntoViewIfNeeded();
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block:last-child")?.dataset.loaded);
        assert.equal(await blocks.last().locator(".line").last().innerText(), "15000");
        assert.equal(await color(blocks.last().locator("span").last()), red);

        // A longer one isn't as tall as its lines would be: a page can be
        // only so tall (2^25 px in Chromium, which crashes trying on some
        // systems).
        await c.run("seq 300000");
        const height = await cmd.locator(".cell.stdout").evaluate((el) => el.getBoundingClientRect().height);
        assert.ok(height < 1_100_000, `${height}px`);
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block:last-child .line:last-child")?.textContent === "300000");

        // Copying copies all of it.
        await c.run("seq 12000");
        await c.press("Control+k");
        await c.press("Control+Shift+C");
        await c.page.waitForSelector("rag-status .notice");
        assert.equal(await c.page.evaluate(() => navigator.clipboard.readText()), `$ seq 12000\n${seq(12000)}\n`);
        await c.press("Escape");
        assert.deepEqual(c.errors, []);
    });

    await t.test("a form feed starts a new page of output", async () => {
        await c.run(String.raw`printf 'one\ntwo\n\fthree\n\f\ffour\n'`);
        const cells = c.page.locator(".command").last().locator(".cell.stdout");
        assert.deepEqual(await cells.locator(".body").allInnerTexts(), ["one\ntwo", "three", "four"]);
        assert.deepEqual(await cells.evaluateAll((els) => els.map((el) => el.classList.contains("page"))), [false, true, true]);
        if (process.env.SHOTS) {
            await c.run("seq 30 | pr -l 15 -h numbers");
            await c.page.screenshot({path: `${process.env.SHOTS}/pages.png`});
        }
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
