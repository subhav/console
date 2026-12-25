// A session in two windows: both show it, and either uses it.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

test("a session in two windows", {skip}, async (t) => {
    const {url} = await startServer();
    const a = await open(url);
    await a.run("echo first");
    const id = await a.eval((el) => el.session.id);
    const b = await open(`${url}&session=${id}`);
    await b.page.setViewportSize({width: 600, height: 500});
    /** Waits for text in a page's output. */
    const shows = (/** @type {import("./harness.js").Console} */ c, /** @type {string | RegExp} */ text) => c.page.locator(".cell.stdout", {hasText: text}).waitFor({timeout: 5000});
    const cols = (/** @type {import("./harness.js").Console} */ c) => c.eval((el) => el.session.cols);

    await t.test("is shown in both, with what each runs and types", async () => {
        await shows(b, "first");
        await b.run("read x; echo got $x", {wait: false});
        await a.page.locator(".command.running", {hasText: "read x"}).waitFor({timeout: 5000});
        await a.page.waitForFunction(() => document.querySelector("rag-console").session.waiting);
        await a.page.locator(".current .cm-content").focus();
        await a.page.keyboard.type("typed\n");
        await shows(a, "got typed");
        await shows(b, "got typed");
        await a.run("cd /tmp; false");
        await b.page.locator(".command.failed").waitFor({timeout: 5000});
        assert.equal(await b.eval((el) => el.session.dir), "/tmp");
        assert.equal(await b.eval((el) => el.session.history.at(-1)), "cd /tmp; false");
    });

    await t.test("has the size of the one that runs a command, from its start", async () => {
        assert.notEqual(await cols(a), await cols(b));
        for (const [n, c] of [a, b, a].entries()) {
            await c.run(`echo ${n}: $(stty size)`);
            await shows(c, new RegExp(`${n}: \\d+ ${await cols(c)}`));
        }
    });

    await t.test("shows a full screen in both, at that size", async () => {
        // It fills the screen each time, scrolling if that's smaller than
        // it was told: "drawn" would be lost.
        await b.run("bash -c 'draw() { read -r rows cols < <(stty size); printf \"\\e[2J\\e[Hdrawn $rows $cols\"; for ((i = 1; i < rows; i++)); do echo; done; }; printf \"\\e[?1049h\\e[1;$(stty size | cut -d\\  -f1)r\"; trap r=1 WINCH; draw; while :; do read -rsn1 -t .1 k; [ \"$r\" ] && r= && draw; done'", {wait: false});
        for (const c of [a, b]) await c.page.locator(".full-screen", {hasText: `drawn`}).waitFor({timeout: 5000});
        await a.page.locator(".full-screen", {hasText: ` ${await cols(b)}`}).waitFor({timeout: 5000});
        await a.press("x");
        for (const c of [a, b]) await c.page.locator(".full-screen", {hasText: ` ${await cols(a)}`}).waitFor({timeout: 5000});
        await a.press("Control+\\");
        for (const c of [a, b]) await c.idle();
    });

    await t.test("goes on in one as the other closes, and is told of its exit", async () => {
        await b.page.reload();
        await shows(b, "first");
        await b.run("echo last");
        await shows(a, "last");
        await a.run("exit 3", {wait: false});
        for (const c of [a, b]) await c.page.getByText("Shell exited").waitFor({timeout: 5000});
    });
    assert.deepEqual([a.errors, b.errors], [[], []]);
});
