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
        assert.equal(await c.page.evaluate(() => location.hash), "#~/project", "the folder, in place of the token");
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

    await t.test("in console.exe's window, the zoom keys size the text, which the app keeps", async () => {
        const c = await open(url, {origin: "http://wails.localhost"});
        await c.page.addInitScript(() => {
            const w = /** @type {any} */ (window);
            w.asked = [];
            w.chrome = {webview: {postMessage: (/** @type {string} */ m) => w.asked.push(m)}};
        });
        await c.page.reload();
        await c.page.waitForSelector(".current .cm-content");
        await c.prompt.click();
        for (const k of ["Control+Equal", "Control+Shift+Equal", "Control+NumpadAdd", "Control+Minus", "Control+NumpadSubtract", "Control+0"]) await c.page.keyboard.press(k);
        const asked = () => c.page.evaluate(() => /** @type {any} */ (window).asked.splice(0).filter((/** @type {string} */ m) => m.startsWith("text:")));
        assert.deepEqual(await asked(), ["text:14", "text:15", "text:16", "text:15", "text:14", "text:0"]);
        // A program that reads keys doesn't get them, as in a terminal's window.
        await c.run("bash -c 'read -rsn1 k; echo got $k'", {wait: false});
        await c.page.waitForFunction(() => /** @type {any} */ (document.querySelector("rag-console")).session.raw);
        for (const k of ["Control+Equal", "Control+Minus"]) await c.page.keyboard.press(k);
        assert.deepEqual(await asked(), ["text:14", "text:0"]);
        await c.page.keyboard.press("x");
        await c.page.getByText("got x").waitFor();
    });

    await t.test("in console.exe's window, the accent color changes as the user's does", async () => {
        const c = await open(url, {origin: "http://wails.localhost"});
        await c.page.addInitScript(() => {
            const w = /** @type {any} */ (window);
            w.asked = [];
            w.chrome = {webview: {postMessage: (/** @type {string} */ m) => w.asked.push(m)}};
        });
        await c.page.reload();
        await c.page.waitForSelector(".current .cm-content");
        assert.ok(await c.page.evaluate(() => /** @type {any} */ (window).asked.includes("wails:runtime:ready")), "Wails may run scripts");
        const color = () => c.page.locator(".cell.current.idle > .gutter").evaluate((el) => getComputedStyle(el).color);
        const ours = await color();
        // As native_windows.go does.
        await c.page.evaluate(() => dispatchEvent(new CustomEvent("accent", {detail: "rgb(3,131,135)"})));
        const teal = await color();
        assert.notEqual(teal, ours);
        await c.page.evaluate(() => dispatchEvent(new CustomEvent("accent", {detail: "rgb(227,0,140)"})));
        const pink = await color();
        assert.notEqual(pink, teal);
        await c.page.reload();
        await c.page.waitForSelector(".cell.current.idle");
        assert.equal(await color(), pink, "kept");
        assert.deepEqual(c.errors, []);
    });

    await t.test("isn't let in from another origin", async () => {
        const c = await open(url, {origin: "http://elsewhere.localhost", started: false});
        await c.page.waitForTimeout(1500);
        assert.equal(await c.eval((el) => el.session.connected), false);
        assert.equal(await c.page.locator(".starting").count(), 1, "no console");
    });
});
