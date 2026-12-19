// The client served by something other than the app, as console.exe's
// window serves its own (from http://wails.localhost), connects to the
// app it's told of. Pages from other origins are kept out.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startApp, open, skip} from "./harness.js";

test("a client served elsewhere", {skip}, async (t) => {
    const {url} = await startApp();

    await t.test("connects to the app it's told of", async () => {
        const c = await open(url, {origin: "http://wails.localhost"});
        await c.run("echo hi");
        assert.equal(await c.lastOutput(), "hi");
        assert.equal(await c.page.evaluate(() => location.hash), "", "the token left the address");
        assert.deepEqual(c.errors, []);
    });

    await t.test("isn't let in from another origin", async () => {
        const c = await open(url, {origin: "http://elsewhere.localhost", started: false});
        await c.page.waitForTimeout(1500);
        assert.equal(await c.eval((el) => el.session.connected), false);
        assert.equal(await c.page.locator(".starting").count(), 1, "no console");
    });
});
