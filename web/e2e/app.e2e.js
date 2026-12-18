// App mode (-app): the launcher opens a window, relays a session to it, and
// lives only as long as a window is open.
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync, existsSync} from "node:fs";
import {join} from "node:path";
import {startApp, open, skip} from "./harness.js";

test("app mode", {skip}, async (t) => {
    const {args, url, config, proc} = await startApp();
    const exited = new Promise((resolve) => proc.on("exit", (code) => resolve(code)));

    await t.test("opens a Chromium browser in app mode", async () => {
        assert.equal(args.length, 1);
        assert.match(args[0], /^--app=http:\/\/127\.0\.0\.1:\d+\/#token=\w+&app$/);
    });

    await t.test("survives a reload, and exits once its window closes", async () => {
        const c = await open(url);
        await c.run("echo hi");
        // A resize is kept, for the next window.
        await c.page.setViewportSize({width: 640, height: 420});
        const saved = join(config, "raggedy-console", "window.json");
        for (let i = 0; i < 50 && !existsSync(saved); i++) await new Promise((r) => setTimeout(r, 50));
        assert.equal(JSON.parse(readFileSync(saved, "utf8")).width, 640);
        // Keep the page's WebSockets where the test can close them.
        await c.page.addInitScript(() => {
            const Real = WebSocket;
            window.sockets = [];
            window.WebSocket = class extends Real {
                constructor(...args) {
                    super(...args);
                    window.sockets.push(this);
                }
            };
        });
        await c.page.reload();
        await c.page.waitForTimeout(4000); // longer than the 3s a reload gets
        assert.equal(proc.exitCode, null, "still running");
        await c.page.waitForSelector(".cell.current .cm-content");

        // A connection lost without a goodbye, as when the computer sleeps:
        // the launcher waits, and the window reconnects, to a new shell.
        await c.run("cd /");
        await c.page.evaluate(() => window.sockets.at(-1).close());
        await c.page.waitForFunction(() => document.querySelector("rag-status")?.textContent.includes("Reconnected"));
        await c.page.waitForTimeout(4000);
        assert.equal(proc.exitCode, null, "still running after a lost connection");
        await c.run("pwd");
        const pwd = (await c.page.locator(".command").last().locator(".cell.stdout .body").textContent()).trim();
        assert.ok(pwd.startsWith("/") && pwd !== "/", `a new shell, where it starts: ${pwd}`);
        await c.page.close();
        const code = await Promise.race([exited, new Promise((r) => setTimeout(() => r("still running"), 6000))]);
        assert.equal(code, 0);
    });

    await t.test("the next window opens where the last one was", async () => {
        const next = await startApp({config});
        assert.match(next.url, /&app&window=-?\d+,-?\d+,640,420$/);
    });
});
