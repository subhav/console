// Selecting commands with the mouse, typing from a selected command, and
// finding in one command.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

test("selection", {skip}, async (t) => {
    const {url} = await startServer();
    const c = await open(url);
    for (const cmd of ["echo one", "seq 60", "echo three"]) await c.run(cmd);
    const top = () => c.page.evaluate(() => document.querySelector(".cells").scrollTop);
    /** Where a line of seq 60's output is on screen, scrolled into view. */
    const line = (text) => c.page.evaluate((text) => {
        const cell = [...document.querySelectorAll(".command")].find((el) => el.getAttribute("aria-label") === "seq 60")
            .querySelector(".cell.stdout");
        const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
        for (let n; (n = walker.nextNode());) {
            if (n.data !== text) continue;
            const range = document.createRange();
            range.selectNodeContents(n);
            n.parentElement.scrollIntoView({block: "nearest"});
            const r = range.getBoundingClientRect();
            return {x: r.x, y: r.y, width: r.width, height: r.height};
        }
        throw new Error(`no line ${text}`);
    }, text);
    /** @param {string} text */
    const clickLine = async (text) => {
        const r = await line(text);
        await c.page.mouse.click(r.x + r.width / 2, r.y + r.height / 2);
    };

    await t.test("a click in a command selects it, where it is", async () => {
        const r = await line("55");
        const before = await top();
        await c.page.mouse.click(r.x + r.width / 2, r.y + r.height / 2);
        assert.equal(await c.selected(), "seq 60");
        assert.equal(await top(), before, "the view stays put");
    });

    await t.test("typing on a selected command types at the prompt", async () => {
        await c.page.keyboard.type("pwd");
        assert.equal(await c.selected(), null);
        assert.equal(await c.doc(), "pwd");
        await c.eval((el) => el.prompt.dispatch({changes: {from: 0, to: el.prompt.state.doc.length}}));
    });

    await t.test("dragging selects text, not the command", async () => {
        const a = await line("50");
        const b = await line("53");
        await c.page.mouse.move(a.x + 1, a.y + a.height / 2);
        await c.page.mouse.down();
        await c.page.mouse.move(b.x + b.width, b.y + b.height / 2, {steps: 5});
        await c.page.mouse.up();
        assert.equal(await c.selected(), null);
        assert.match(await c.page.evaluate(() => getSelection().toString()), /51\n52/);
        await c.page.evaluate(() => getSelection().removeAllRanges());
    });

    await t.test("find on a selected command finds in it alone, until widened", async () => {
        const matches = () => c.eval((el) => el.finder.matches.length);
        await clickLine("55");
        await c.press("Control+f");
        assert.match(await c.page.locator(".find-scope").innerText(), /in:\s*seq 60/);
        await c.page.keyboard.type("e");
        await c.page.waitForFunction(() => document.querySelector(".find-status").textContent.startsWith("1 of 1"));
        await c.press("Backspace"); // the query
        await c.press("Backspace"); // the scope
        assert.equal(await c.page.locator(".find-scope").count(), 0);
        await c.page.keyboard.type("e");
        await c.page.waitForFunction(() => document.querySelector("rag-console").finder.matches.length > 1);
        assert.ok(await matches() > 1);
        await c.press("Escape");
    });

    await t.test("moving to a command in view doesn't scroll; one out of view scrolls only as far as needed", async () => {
        for (const cmd of ["echo a", "echo b", "echo c", "seq 100"]) await c.run(cmd);
        const cmdTop = (name) => c.page.evaluate((name) => document.querySelector(`.command[aria-label="${name}"]`).offsetTop, name);
        // echo a to c in the middle of the view, with room below to scroll.
        await c.page.evaluate((y) => { document.querySelector(".cells").scrollTop = y; }, await cmdTop("echo a") - 120);
        await c.page.locator('.command[aria-label="echo c"] .cell.input').click({position: {x: 300, y: 5}});
        assert.equal(await c.selected(), "echo c");
        const before = await top();
        await c.press("Control+k");
        assert.equal(await c.selected(), "echo b");
        assert.equal(await top(), before, "echo b was in view");
        await c.press("Escape");
        // From the top, the last command is below: it scrolls to show it.
        await c.page.evaluate(() => { document.querySelector(".cells").scrollTop = 0; });
        await c.press("Control+k");
        assert.equal(await c.selected(), "seq 100");
        // To within a pixel: offsetTop is rounded, and lines aren't whole pixels tall.
        const [at, want] = [await top(), await cmdTop("seq 100")];
        assert.ok(Math.abs(at - want) <= 1, `too tall to show whole: its top at the top (${at}, ${want})`);
        await c.press("Escape");
    });

    await t.test("zoomed, a command moved to the top has no shadow under its input", async () => {
        // Zoomed, scrollTop comes back a fraction off the command's top.
        await c.page.evaluate(() => { document.documentElement.style.zoom = "1.25"; });
        try {
            for (const name of ["seq 100", "echo c", "echo b", "echo a"]) {
                await c.press("Control+k");
                assert.equal(await c.selected(), name);
                await c.page.evaluate(() => new Promise(requestAnimationFrame));
                const stuck = await c.page.locator(".command .cell.input.stuck").count();
                const at = await c.page.evaluate(() => document.querySelector(".cells").scrollTop
                    - document.querySelector(".command.selected").offsetTop);
                if (Math.abs(at) < 1) assert.equal(stuck, 0, `${name}, at its top`);
            }
        } finally {
            await c.press("Escape");
            await c.page.evaluate(() => { document.documentElement.style.zoom = ""; });
        }
    });

    await t.test("a click below the prompt, or on its folder, focuses it", async () => {
        const isPrompt = () => c.page.evaluate(() => document.activeElement?.classList.contains("cm-content"));
        for (const where of [".spacer", ".cell.current .dir", ".cell.current > .gutter"]) {
            await c.page.evaluate(() => document.activeElement.blur());
            await c.page.locator(where).click({position: {x: 2, y: 2}});
            assert.ok(await isPrompt(), where);
        }
    });

    assert.deepEqual(c.errors, []);
});
