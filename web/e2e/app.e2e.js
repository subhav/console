// The console as an app (console, with no command): it opens a browser's
// window, relays a session to it, and lives only as long as a window is open.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startApp, open, sessions, skip} from "./harness.js";

test("app mode", {skip}, async (t) => {
    const {args, url, proc, env} = await startApp();
    const exited = new Promise((resolve) => proc.on("exit", (code) => resolve(code)));

    await t.test("opens a Chromium browser in app mode", async () => {
        assert.equal(args.length, 1);
        assert.match(args[0], /^--app=http:\/\/127\.0\.0\.1:\d+\/#token=\w+&app$/);
    });

    await t.test("keeps its session through a reload and a lost connection, and exits once its window closes", async () => {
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
        await c.page.waitForSelector(".cell.current .cm-content");
        assert.deepEqual(await c.eval((el) => el.session.commandList.map((c) => c.input)), ["echo hi"], "the same shell");
        await c.page.getByText("hi", {exact: true}).waitFor();
        await c.page.waitForTimeout(4000); // longer than the 3s a reload gets
        assert.equal(proc.exitCode, null, "still running");

        // A connection lost without a goodbye, as when the computer sleeps:
        // the window attaches to the session again, its command still
        // running.
        await c.run("sleep 100", {wait: false});
        await c.page.evaluate(() => window.sockets.at(-1).close());
        await c.page.waitForFunction(() => window.sockets.length === 2 && window.sockets[1].readyState === WebSocket.OPEN);
        await c.page.waitForFunction(() => {
            const s = document.querySelector("rag-console").session;
            return s.connected && s.running?.input === "sleep 100";
        });
        await c.page.keyboard.press("Control+c");
        await c.run("echo back");
        await c.page.getByText("back", {exact: true}).waitFor();
        assert.equal(sessions(env).length, 1);

        // The window goes, and so does the app. The session, told so,
        // doesn't wait long for it to come back.
        await c.page.close();
        const code = await Promise.race([exited, new Promise((r) => setTimeout(() => r("still running"), 6000))]);
        assert.equal(code, 0);
        assert.match(sessions(env)[0], /detached/);
    });
});
