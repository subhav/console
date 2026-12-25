// A program that uses the full screen draws in its command's output.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

// Whether there's a key, once the terminal has waited for one, as stty says.
// (Not bash's read -t, which loses a key, or a trap, that comes as its time is up.)
const key = '[ "$(dd bs=1 count=1 2>/dev/null)" ]';

test("full screen", {skip}, async (t) => {
    const {url} = await startServer({env: {TERM: "xterm-256color"}});
    const c = await open(url);
    for (let i = 0; i < 3; i++) await c.run(`seq ${i * 20 + 1} ${i * 20 + 20}`);
    const screen = c.page.locator(".output > .screen .xterm-screen");
    const rawFocused = () => c.page.waitForFunction(() => document.activeElement?.classList.contains("raw-input"));

    const rows = await c.eval((el) => el.session.rows);

    await t.test("vim draws its screen, the view's height, and takes keys", async () => {
        await c.run("vim -u NONE -N notes.txt", {wait: false});
        await screen.waitFor();
        await rawFocused();
        await c.page.keyboard.type("ihello from vim");
        await c.press("Escape");
        await c.page.waitForFunction(() => document.querySelector(".xterm-rows")?.textContent?.includes("hello from vim"));
        if (process.env.SHOTS) await c.page.screenshot({path: `${process.env.SHOTS}/vim.png`});
        const fits = await c.page.evaluate(() => {
            const cells = /** @type {HTMLElement} */ (document.querySelector(".cells")).getBoundingClientRect();
            const s = /** @type {HTMLElement} */ (document.querySelector(".xterm-screen")).getBoundingClientRect();
            const session = /** @type {any} */ (document.querySelector("rag-console")).session;
            return {bottom: s.bottom <= cells.bottom + 1, slack: cells.bottom - s.bottom, top: s.top >= cells.top, rows: session.rows};
        });
        assert.ok(fits.top && fits.bottom, JSON.stringify(fits));
        assert.ok(fits.slack < 20, `fills the view: ${JSON.stringify(fits)}`);
        // The output before it is hidden, as in a terminal.
        assert.equal(await c.page.locator(".command").last().locator(".cell.stdout:visible").count(), 0);
    });

    await t.test("leaving it brings back the output, and the size", async () => {
        await c.page.keyboard.type(":wq\n");
        await c.idle();
        assert.equal(await screen.count(), 0);
        assert.equal(await c.run("cat notes.txt").then(() => c.lastOutput()), "hello from vim");
        assert.equal(await c.eval((el) => el.session.rows), rows, "the whole view again");
        if (process.env.SHOTS) await c.page.screenshot({path: `${process.env.SHOTS}/after.png`});
    });

    await t.test("one that leaves it and takes it again when resized, as nano does, isn't resized for that", async () => {
        await c.run(String.raw`(trap r=1 WINCH; printf '\e[?1049h'; stty -icanon -echo min 0 time 1; until ${key}; do [ "$r" ] && r= && printf '\e[?1049l\e[?1049h%s' "$((++n)) resized to $(stty size)"; done; printf '\e[?1049l')`, {wait: false});
        const said = () => c.page.waitForFunction(() => document.querySelector(".xterm-rows")?.textContent?.match(/(\d+) resized to (\d+)/)?.slice(1).map(Number)).then((r) => r.jsonValue());
        await said();
        await c.page.waitForTimeout(700); // for as long as it might go on
        const [times, had] = await said();
        assert.ok(times <= 2, `resized ${times} times`);
        const size = /** @type {{width: number, height: number}} */ (c.page.viewportSize());
        await c.page.setViewportSize({...size, height: size.height + 100});
        await c.page.waitForFunction((had) => Number(document.querySelector(".xterm-rows")?.textContent?.match(/resized to (\d+)/)?.[1]) > had, had);
        await c.page.setViewportSize(size);
        await rawFocused();
        await c.page.keyboard.type("q");
        await c.idle();
        assert.equal(await c.eval((el) => el.session.rows), rows, "the whole view again");
    });

    await t.test("top too, which takes the main screen", async () => {
        const shows = (/** @type {string} */ text) => c.page.waitForFunction((text) => document.querySelector(".xterm-rows")?.textContent?.includes(text), text);
        await c.run("echo before; top; echo after", {wait: false});
        await shows("load average");
        assert.equal(await c.page.locator(".xterm-cursor").count(), 0, "its cursor is hidden");
        if (process.env.SHOTS) await c.page.screenshot({path: `${process.env.SHOTS}/top.png`});
        await c.page.reload();
        await shows("load average");
        assert.equal(await c.page.locator(".xterm-cursor").count(), 0, "and after a reload, which top doesn't know of");
        await rawFocused();
        await c.page.keyboard.type("h");
        await shows("Help for Interactive Commands");
        await c.press("Escape");
        await shows("load average");
        await c.page.keyboard.type("q");
        await c.idle();
        assert.equal(await screen.count(), 0);
        assert.deepEqual((await c.lastOutput()).split("\n").filter(Boolean), ["before", "after"]);
        if (process.env.SHOTS) await c.page.screenshot({path: `${process.env.SHOTS}/topped.png`});
    });

    await t.test("the view scrolls away from it, and it stays live", async () => {
        // A clock, on the full screen, until a key.
        await c.run(String.raw`printf '\e[?1049h'; i=0; (stty -icanon -echo min 0 time 1; until ${key}; do printf '\e[Htick %d' $((i++)); done); stty sane; printf '\e[?1049l'`, {wait: false});
        await screen.waitFor();
        const top = () => c.page.locator(".cells").evaluate((el) => el.scrollTop);
        await c.page.waitForFunction(() => document.querySelector(".xterm-rows")?.textContent?.includes("tick"));
        // All of it is in view, once it has its size.
        await c.page.waitForFunction(() => {
            const el = document.querySelector(".cells"), rows = document.querySelectorAll(".xterm-rows > *").length;
            return rows > 24 && el.scrollHeight - el.scrollTop - el.clientHeight < 2;
        }, undefined, {timeout: 5000});
        const before = await top();
        await c.page.mouse.move(400, 250);
        await c.page.mouse.wheel(0, -400);
        await c.page.waitForFunction((before) => document.querySelector(".cells").scrollTop < before - 200, before);
        const clock = () => c.page.locator(".xterm-rows > :first-child").textContent();
        const was = await clock();
        await c.page.waitForFunction((was) => document.querySelector(".xterm-rows > :first-child")?.textContent !== was, was);
        assert.ok(await top() < before - 200, "still scrolled away");
        if (process.env.SHOTS) await c.page.screenshot({path: `${process.env.SHOTS}/scrolled.png`});
        // Scrolled to the bottom, it's back in place: nothing is below it.
        await c.page.mouse.wheel(0, 4000);
        await c.page.waitForFunction((before) => document.querySelector(".cells").scrollTop >= before - 1, before);
        assert.ok(Math.abs(await top() - before) <= 1, "no further than where it was");
        // Keys go to it, and bring it back into view, as a terminal does.
        await c.page.mouse.wheel(0, -400);
        await c.page.waitForFunction((before) => document.querySelector(".cells").scrollTop < before - 200, before);
        await c.page.locator(".raw-input").focus();
        await c.page.keyboard.type("q");
        await c.idle();
        assert.equal(await screen.count(), 0);
    });

    await t.test("rows kept at the bottom stay under the output, and in view", async () => {
        // As apt draws its progress bar.
        await c.run(String.raw`rows=${rows}; printf '\n\e7\e[0;%dr\e8\e[1A' $((rows - 1)); for i in {1..80}; do printf '\e7\e[%d;0fbar %d\e8line %d\n' $rows $i $i; done; read -rsn1; printf '\n\e7\e[0;%dr\e8\e[1A\e[J' $rows`, {wait: false});
        const footer = c.page.locator(".command .cell.footer");
        const shows = () => c.page.waitForFunction(() => document.querySelector(".cell.footer .body")?.textContent === "bar 80");
        await shows();
        await rawFocused();
        const cells = await c.page.locator(".command").last().locator(".cell.stdout:not(.footer) .body").allInnerTexts();
        assert.ok(!cells.join("").includes("bar"));
        const bottom = () => footer.evaluate((el) => {
            const view = /** @type {HTMLElement} */ (el.closest(".cells"));
            return view.getBoundingClientRect().bottom - el.getBoundingClientRect().bottom;
        });
        await c.page.mouse.move(400, 250);
        await c.page.mouse.wheel(0, -500);
        await c.page.waitForFunction(() => {
            const el = document.querySelector(".cells");
            return el.scrollHeight - el.scrollTop - el.clientHeight > 300;
        });
        assert.ok(Math.abs(await bottom()) <= 1, "at the bottom of the view");
        if (process.env.SHOTS) await c.page.screenshot({path: `${process.env.SHOTS}/footer.png`});
        await c.page.reload();
        await shows();
        await rawFocused();
        await c.page.keyboard.type("q");
        await c.idle();
        assert.equal(await footer.locator(":visible").count(), 0);
        assert.match(await c.lastOutput(), /line 79\nline 80\s*$/);
    });

    assert.deepEqual(c.errors, []);
});
