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
        await c.page.keyboard.type("lsx");
        assert.equal(await c.selected(), null);
        assert.equal(await c.doc(), "lsx");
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

    assert.deepEqual(c.errors, []);
});
