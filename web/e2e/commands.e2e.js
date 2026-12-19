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

    await t.test("a long output shows its end, and earlier lines as they're scrolled to", async () => {
        const seq = (n) => Array.from({length: n}, (_, i) => i + 1).join("\n");
        const cmd = c.page.locator(".command").last();
        const shown = () => cmd.locator(".cell.stdout > .body").evaluate((el) => el.textContent);
        await c.run("printf 'x\\033[1;31m'; seq 15000"); // red from the start
        const note = cmd.locator(".omitted");
        assert.match(await note.innerText(), /^… [\d,]+ earlier lines$/);
        assert.ok(!(await shown()).startsWith("x1\n"));
        // Each time the note's scrolled to, more come before what's shown,
        // which stays where it was.
        for (let loads = 0; await note.count(); loads++) {
            assert.ok(loads < 8, "loads in steps");
            const first = await cmd.locator(".cell.stdout .block").first().elementHandle();
            await note.scrollIntoViewIfNeeded();
            const at = await first.evaluate((el) => el.getBoundingClientRect().top);
            await c.page.waitForFunction((el) => el.previousElementSibling?.classList.contains("block"), first);
            const moved = await first.evaluate((el, at) => el.getBoundingClientRect().top - at, at);
            assert.ok(Math.abs(moved) < 2, `moved ${moved}px`); // as heights are rounded
        }
        assert.equal((await shown()).trimEnd(), `x${seq(15000)}`);
        assert.equal(await cmd.locator(".cell.stdout .block").first().locator("span").first().evaluate((el) => getComputedStyle(el).color),
            await cmd.locator(".cell.stdout .block").last().locator("span").last().evaluate((el) => getComputedStyle(el).color));

        // Copying copies all of it.
        await c.run("seq 12000");
        await c.press("Control+k");
        await c.press("Control+Shift+C");
        await c.page.waitForSelector("rag-status .notice");
        assert.equal(await c.page.evaluate(() => navigator.clipboard.readText()), `$ seq 12000\n${seq(12000)}\n`);
        assert.equal(await note.count(), 0);
        await c.press("Escape");
        assert.deepEqual(c.errors, []);
    });

    await t.test("a form feed starts a new page of output", async () => {
        await c.run(String.raw`printf 'one\ntwo\n\fthree\n\f\ffour\n'`);
        const cells = c.page.locator(".command").last().locator(".cell.stdout");
        assert.deepEqual(await cells.locator(".body").allInnerTexts(), ["one\ntwo\n", "three\n", "four\n"]);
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
