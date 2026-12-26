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
        await c.type("pwd");
        assert.equal(await c.selected(), null);
        assert.equal(await c.doc(), "pwd");
        await c.clear();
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
        await c.type("e");
        await c.page.waitForFunction(() => document.querySelector(".find-status").textContent.startsWith("1 of 1"));
        await c.press("Backspace"); // the query
        await c.press("Backspace"); // the scope
        assert.equal(await c.page.locator(".find-scope").count(), 0);
        await c.type("e");
        await c.when((el) => el.finder.matches.length > 1);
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
        for (const where of [".spacer", ".cell.current .dir", ".cell.current > .gutter"]) {
            await c.page.evaluate(() => document.activeElement.blur());
            await c.page.locator(where).click({position: {x: 2, y: 2}});
            assert.ok(await c.focused(), where);
        }
    });
});

test("of a long command, its first lines stay in view once it's scrolled past", {skip}, async (t) => {
    const {url} = await startServer();
    const c = await open(url);
    const text = Array.from({length: 60}, (_, i) => `line ${i + 1} of it`).join("\n");
    await c.page.keyboard.insertText(`cat <<'END'\n${text}\nEND`);
    await c.run("");
    await c.run("echo short; seq 200");

    /** Scrolls so far into a command: how much of its input shows, and what. @param {string} name @param {number} by */
    const at = async (name, by) => {
        await c.page.evaluate(([name, by]) => {
            const el = [...document.querySelectorAll(".command")].find((e) => e.getAttribute("aria-label").startsWith(name));
            document.querySelector(".cells").scrollTop = el.offsetTop + by;
        }, [name, by]);
        await c.page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
        return c.page.evaluate((name) => {
            const el = [...document.querySelectorAll(".command")].find((e) => e.getAttribute("aria-label").startsWith(name));
            const input = el.querySelector(".cell.input"), top = document.querySelector(".cells").getBoundingClientRect().top;
            const {width, left} = input.getBoundingClientRect();
            const under = document.elementFromPoint(left + width / 2, top + 5);
            return {shows: Math.round(input.getBoundingClientRect().bottom - top), stuck: input.classList.contains("stuck"),
                body: el.getBoundingClientRect().height, input: input.contains(under), text: Math.round(input.querySelector(".input-text").getBoundingClientRect().top - top)};
        }, name);
    };

    await t.test("it scrolls as any text does, and then three lines of it stay", async () => {
        const whole = await at("cat", 0);
        assert.ok(whole.shows > 1000 && !whole.stuck, JSON.stringify(whole));
        const part = await at("cat", 500);
        assert.equal(part.shows, whole.shows - 500);
        const past = await at("cat", whole.shows - 20);
        assert.ok(past.stuck && past.input && past.shows > 50 && past.shows < 70, JSON.stringify(past));
        assert.ok(past.text >= 0 && past.text < 5, `its first line is at the top: ${past.text}`);
        assert.ok(Math.abs(past.body - whole.body) < 1, "nothing moves");
        assert.deepEqual(await at("cat", 0), whole);
    });

    await t.test("a short one is as it was", async () => {
        const whole = await at("echo short", 0);
        assert.deepEqual(await at("echo short", 300), {...whole, stuck: true});
    });

    await t.test("what's found in it is scrolled to", async () => {
        await at("cat", 1150);
        await c.press("Control+f");
        await c.page.keyboard.type("END'");
        await c.page.waitForFunction(() => document.querySelector(".cells").scrollTop < 100);
        await c.press("Escape");
    });
});
