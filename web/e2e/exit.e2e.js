// The shell's end: Ctrl-D, and the window closing as it exits.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

test("exit", {skip}, async (t) => {
    const {url} = await startServer();
    // A page Playwright opens has history (about:blank), so the browser
    // won't let a script close it: the close is recorded instead.
    /** @param {import("./harness.js").Console} c */
    const closing = async (c) => {
        await c.page.evaluate(() => { window.close = () => { window.closed_ = true; }; });
        return () => c.page.waitForFunction(() => window.closed_ === true, null, {timeout: 5000});
    };

    await t.test("Ctrl-D on an empty prompt ends the shell and closes the window", async () => {
        const c = await open(url);
        await c.run("false"); // closed all the same: asked for
        await c.prompt.click();
        const closed = await closing(c);
        await c.press("Control+d");
        await closed();
    });

    await t.test("Ctrl-D with text typed doesn't close", async () => {
        const c = await open(url);
        await c.prompt.click();
        await c.page.keyboard.type("echo");
        await c.press("Control+d");
        await c.run("true");
        assert.equal(c.page.isClosed(), false);
        await c.page.close();
    });

    await t.test("an exit that fails leaves the window, saying so", async () => {
        const c = await open(url);
        await closing(c);
        await c.run("exit 3", {wait: false});
        await c.page.waitForSelector("text=Shell exited (3)");
        await c.page.waitForTimeout(200);
        assert.equal(await c.page.evaluate(() => window.closed_), undefined);
        await c.page.close();
    });

    await t.test("exit closes the window", async () => {
        const c = await open(url);
        const closed = await closing(c);
        await c.run("exit", {wait: false});
        await closed();
    });
});
