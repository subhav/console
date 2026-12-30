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

    const rows = await c.eval((el) => el.session.rows);

    await t.test("vim draws its screen, the view's height, and takes keys", async () => {
        await c.start("vim -u NONE -N notes.txt");
        await screen.waitFor();
        await c.raw();
        await c.type("ihello from vim");
        await c.press("Escape");
        await c.page.waitForFunction(() => document.querySelector(".xterm-rows")?.textContent?.includes("hello from vim"));
        await c.shot("vim");
        const fits = await c.page.evaluate(() => {
            const cells = document.querySelector(".cells").getBoundingClientRect();
            const s = document.querySelector(".xterm-screen").getBoundingClientRect();
            const session = document.querySelector("rag-console").session;
            return {bottom: s.bottom <= cells.bottom + 1, slack: cells.bottom - s.bottom, top: s.top >= cells.top, rows: session.rows};
        });
        assert.ok(fits.top && fits.bottom, JSON.stringify(fits));
        assert.ok(fits.slack < 20, `fills the view: ${JSON.stringify(fits)}`);
        // The output before it is hidden, as in a terminal.
        assert.equal(await c.last.locator(".cell.stdout:visible").count(), 0);
    });

    await t.test("leaving it brings back the output, and the size", async () => {
        await c.type(":wq\n");
        await c.idle();
        assert.equal(await screen.count(), 0);
        assert.equal(await c.run("cat notes.txt").then(() => c.output()), "hello from vim");
        assert.equal(await c.eval((el) => el.session.rows), rows, "the whole view again");
        await c.shot("after");
    });

    await t.test("one that leaves it and takes it again when resized, as nano does, isn't resized for that", async () => {
        await c.start(String.raw`(trap r=1 WINCH; printf '\e[?1049h'; stty -icanon -echo min 0 time 1; until ${key}; do [ "$r" ] && r= && printf '\e[?1049l\e[?1049h%s' "$((++n)) resized to $(stty size)"; done; printf '\e[?1049l')`);
        const said = () => c.page.waitForFunction(() => document.querySelector(".xterm-rows")?.textContent?.match(/(\d+) resized to (\d+)/)?.slice(1).map(Number)).then((r) => r.jsonValue());
        await said();
        await c.page.waitForTimeout(700); // for as long as it might go on
        const [times, had] = await said();
        assert.ok(times <= 2, `resized ${times} times`);
        const size = c.page.viewportSize();
        await c.page.setViewportSize({...size, height: size.height + 100});
        await c.page.waitForFunction((had) => Number(document.querySelector(".xterm-rows")?.textContent?.match(/resized to (\d+)/)?.[1]) > had, had);
        await c.page.setViewportSize(size);
        await c.raw();
        await c.type("q");
        await c.idle();
        assert.equal(await c.eval((el) => el.session.rows), rows, "the whole view again");
    });

    await t.test("top too, which takes the main screen", async () => {
        const shows = (text) => c.page.waitForFunction((text) => document.querySelector(".xterm-rows")?.textContent?.includes(text), text);
        await c.start("echo before; top; echo after");
        await shows("load average");
        assert.equal(await c.page.locator(".xterm-cursor").count(), 0, "its cursor is hidden");
        await c.shot("top");
        await c.page.reload();
        await shows("load average");
        assert.equal(await c.page.locator(".xterm-cursor").count(), 0, "and after a reload, which top doesn't know of");
        await c.raw();
        await c.type("h");
        await shows("Help for Interactive Commands");
        await c.press("Escape");
        await shows("load average");
        await c.type("q");
        await c.idle();
        assert.equal(await screen.count(), 0);
        assert.deepEqual((await c.output()).split("\n").filter(Boolean), ["before", "after"]);
        await c.shot("topped");
    });

    await t.test("the view scrolls away from it, and it stays live", async () => {
        // A clock, on the full screen, until a key.
        await c.start(String.raw`printf '\e[?1049h'; i=0; (stty -icanon -echo min 0 time 1; until ${key}; do printf '\e[Htick %d' $((i++)); done); stty sane; printf '\e[?1049l'`);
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
        await c.shot("scrolled");
        // Scrolled to the bottom, it's back in place: nothing is below it.
        await c.page.mouse.wheel(0, 4000);
        await c.page.waitForFunction((before) => document.querySelector(".cells").scrollTop >= before - 1, before);
        assert.ok(Math.abs(await top() - before) <= 1, "no further than where it was");
        // Keys go to it, and bring it back into view, as a terminal does.
        await c.page.mouse.wheel(0, -400);
        await c.page.waitForFunction((before) => document.querySelector(".cells").scrollTop < before - 200, before);
        await c.page.locator(".raw-input").focus();
        await c.type("q");
        await c.idle();
        assert.equal(await screen.count(), 0);
    });

    await t.test("rows kept at the bottom stay under the output, and in view", async () => {
        // As apt draws its progress bar.
        await c.start(String.raw`rows=${rows}; printf '\n\e7\e[0;%dr\e8\e[1A' $((rows - 1)); for i in {1..80}; do printf '\e7\e[%d;0fbar %d\e8line %d\n' $rows $i $i; done; read -rsn1; printf '\n\e7\e[0;%dr\e8\e[1A\e[J' $rows`);
        const footer = c.page.locator(".command .cell.footer");
        const shows = () => c.page.waitForFunction(() => document.querySelector(".cell.footer .body")?.textContent === "bar 80");
        await shows();
        await c.raw();
        const cells = await c.last.locator(".cell.stdout:not(.footer) .body").allInnerTexts();
        assert.ok(!cells.join("").includes("bar"));
        const bottom = () => footer.evaluate((el) => {
            const view = el.closest(".cells");
            return view.getBoundingClientRect().bottom - el.getBoundingClientRect().bottom;
        });
        await c.page.mouse.move(400, 250);
        await c.page.mouse.wheel(0, -500);
        await c.page.waitForFunction(() => {
            const el = document.querySelector(".cells");
            return el.scrollHeight - el.scrollTop - el.clientHeight > 300;
        });
        assert.ok(Math.abs(await bottom()) <= 1, "at the bottom of the view");
        await c.shot("footer");
        await c.page.reload();
        await shows();
        await c.raw();
        await c.type("q");
        await c.idle();
        assert.equal(await footer.locator(":visible").count(), 0);
        assert.match(await c.output(), /line 79\nline 80\s*$/);
    });
});

// As Wails' streams have it: all that has come since the last are handed over at once.
test("a screen has its size before what's drawn in it, however they come", {skip}, async () => {
    const {url} = await startServer();
    const c = await open(url);
    await c.page.addInitScript(() => {
        const {get, set} = /** @type {PropertyDescriptor} */ (Object.getOwnPropertyDescriptor(WebSocket.prototype, "onmessage"));
        Object.defineProperty(WebSocket.prototype, "onmessage", {get, set(f) {
            const come = [];
            set.call(this, (e) => {
                if (come.push(e) === 1) setTimeout(() => come.splice(0).forEach((e) => f(e)), 100);
            });
        }});
    });
    await c.page.reload();
    await c.idle();
    // It draws as it starts, and again only once it's wider.
    await c.start(String.raw`(trap r=1 WINCH; draw() { printf '%b%*s' "$1" "$(tput cols)" end | tr ' ' =; }; stty -icanon -echo min 0 time 1; was=$(tput cols); draw '\e[?1049h'; until ${key}; do [ "$r" ] && r= && [ $(tput cols) != $was ] && was=$(tput cols) && draw '\e[H\e[J'; done; printf '\e[?1049l')`);
    const drawn = async (/** @type {number} */ not) => {
        await c.page.waitForFunction((not) => document.querySelector(".xterm-rows")?.textContent?.includes("end") && document.querySelector("rag-console").session.terminal.cols !== not, not);
        await c.page.waitForTimeout(500);
        const [lines, wide] = await c.page.evaluate(() => [
            [...document.querySelectorAll(".xterm-rows > *")].map((el) => el.textContent?.trim()).filter(Boolean),
            document.querySelector("rag-console").session.terminal.cols,
        ]);
        assert.deepEqual(lines.map((l) => l.length), [wide], lines.join("\n"));
        return wide;
    };
    const wide = await drawn(80);
    await c.page.setViewportSize({width: 1000, height: 500});
    assert.ok(await drawn(wide) > wide);
    await c.raw();
    await c.type("q");
    await c.idle();
});
