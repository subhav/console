// The console as an app (console, with no command): it opens a browser's
// window, relays a session to it, and lives only as long as a window is open.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startApp, open, skip} from "./harness.js";

test("app mode", {skip}, async (t) => {
    const {args, url, proc} = await startApp();
    const exited = new Promise((resolve) => proc.on("exit", (code) => resolve(code)));

    await t.test("opens a Chromium browser in app mode", async () => {
        assert.equal(args.length, 1);
        assert.match(args[0], /^--app=http:\/\/127\.0\.0\.1:\d+\/#token=\w+&app$/);
    });

    await t.test("survives a reload, and exits once its window closes", async () => {
        const c = await open(url);
        await c.run("echo hi");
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
        // the shell went with it, and the window says so, rather than
        // starting another. The app waits for the window to go.
        await c.run("sleep 100", {wait: false});
        await c.page.evaluate(() => window.sockets.at(-1).close());
        await c.page.getByText("The connection was lost, and the shell with it.", {exact: true}).waitFor();
        if (process.env.SHOTS) await c.page.screenshot({path: `${process.env.SHOTS}/lost.png`});
        await c.page.waitForTimeout(4000);
        assert.equal(await c.eval((el) => el.session.connected), false, "no reconnecting");
        assert.equal(await c.page.evaluate(() => window.sockets.length), 1, "no new connection");
        assert.equal(proc.exitCode, null, "still running after a lost connection");
        await c.page.close();
        const code = await Promise.race([exited, new Promise((r) => setTimeout(() => r("still running"), 6000))]);
        assert.equal(code, 0);
    });
});
