// The client served by something other than the app, as console.exe's
// window serves its own (from http://wails.localhost), connects to the
// app it's told of. Pages from other origins are kept out.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startApp, open, sessions, skip} from "./harness.js";

test("a client served elsewhere", {skip}, async (t) => {
    const {url, env} = await startApp();

    await t.test("connects to the app it's told of", async () => {
        const c = await open(url, {origin: "http://wails.localhost"});
        await c.run("echo hi");
        assert.equal(await c.lastOutput(), "hi");
        assert.equal(await c.page.evaluate(() => location.hash), "", "the token left the address");
        assert.deepEqual(c.errors, []);
    });

    await t.test("going without a goodbye, as a WebView2 may, leaves no session waiting", async () => {
        const app = new URL(url);
        const token = new URLSearchParams(app.hash.slice(1)).get("token");
        const ws = new WebSocket(`ws://${app.host}/ws?token=${token}`, /** @type {any} */ ({headers: {origin: "http://wails.localhost"}}));
        /** @type {string} */
        const id = await new Promise((resolve) => {
            ws.onmessage = (e) => {
                const u = JSON.parse(e.data);
                if (u.type === "hello") resolve(u.session);
            };
        });
        ws.close(); // with no reason, not "going away"
        const state = () => sessions(env).find((l) => l.startsWith(id));
        for (let i = 0; i < 50 && /attached/.test(state() ?? ""); i++) await new Promise((r) => setTimeout(r, 50));
        assert.match(state() ?? "", /closing/);
    });

    await t.test("isn't let in from another origin", async () => {
        const c = await open(url, {origin: "http://elsewhere.localhost", started: false});
        await c.page.waitForTimeout(1500);
        assert.equal(await c.eval((el) => el.session.connected), false);
        assert.equal(await c.page.locator(".starting").count(), 1, "no console");
    });
});
