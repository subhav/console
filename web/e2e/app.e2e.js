// The console as an app (console, with no command): it opens a browser's
// window, relays a session to it, and lives only as long as a window is open.
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync, rmSync, existsSync} from "node:fs";
import {join} from "node:path";
import {startApp, startServer, open, sessions, skip} from "./harness.js";

test("app mode", {skip}, async (t) => {
    const {args, url, proc, env} = await startApp();
    const exited = new Promise((resolve) => proc.on("exit", (code) => resolve(code)));

    await t.test("opens a Chromium browser in app mode", async () => {
        assert.equal(args.length, 1);
        assert.match(args[0], /^--app=http:\/\/127\.0\.0\.1:\d+\/#(gtk=3&)?token=\w+&app$/);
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
        await c.page.evaluate(() => {
            window.before = document.querySelector("rag-console").session.running;
            window.sockets.at(-1).close();
        });
        // What it was, until the session's told anew.
        await c.page.waitForFunction(() => {
            const s = document.querySelector("rag-console").session;
            return window.sockets.length === 2 && s.connected && s.running?.input === "sleep 100" && s.running !== window.before;
        });
        await c.page.keyboard.press("Control+c");
        await c.idle();
        await c.run("echo back");
        await c.page.getByText("back", {exact: true}).waitFor();
        assert.equal(sessions(env).length, 1);

        // The window goes, and so does the app. The session, told so,
        // doesn't wait long for it to come back.
        await c.page.close();
        const code = await Promise.race([exited, new Promise((r) => setTimeout(() => r("still running"), 6000))]);
        assert.equal(code, 0);
        assert.match(sessions(env)[0], /closing/);
    });
});

test("a new window starts a shell in the same folder", {skip}, async (t) => {
    await t.test("the app opens another window", async () => {
        const {url, bin} = await startApp();
        const asked = join(bin, "asked");
        /** The page of the window the app has asked the browser for. */
        const window = async () => {
            for (let i = 0; i < 100 && !(existsSync(asked) && readFileSync(asked, "utf8").endsWith("\n")); i++) await new Promise((r) => setTimeout(r, 20));
            const page = readFileSync(asked, "utf8").trim().replace(/^--app=/, "");
            rmSync(asked);
            return page;
        };
        await window();
        const c = await open(url);
        await c.run("mkdir 'a & b' && cd 'a & b'");
        await c.press("Control+n");
        const second = await open(await window());
        await second.run("basename \"$PWD\"");
        assert.equal(await second.lastOutput(), "a & b");
        assert.notEqual(await second.eval((el) => el.session.id), await c.eval((el) => el.session.id));

        // A program reading keys gets Ctrl-N, not Ctrl-Shift-N.
        await c.run("read -rsn1 k; printf %q \"$k\"", {wait: false});
        await c.page.waitForSelector(".raw-input");
        await c.press("Control+Shift+N");
        await window();
        await c.press("Control+n");
        await c.idle();
        assert.equal(await c.lastOutput(), "$'\\016'");
        assert.ok(!existsSync(asked));

        // One whose folder is gone opens in the nearest that isn't.
        await c.run("rmdir \"$PWD\"");
        await c.press("Control+n");
        const third = await open(await window());
        await third.run("basename \"$PWD\"");
        assert.equal(await third.lastOutput(), "project");
        assert.deepEqual([...c.errors, ...second.errors, ...third.errors], []);
    });

    await t.test("a tab opens another beside it", async () => {
        const {url} = await startServer();
        const c = await open(url);
        await c.run("mkdir sub && cd sub");
        const opened = c.page.context().waitForEvent("page");
        await c.press("Control+n");
        const page = await opened;
        await page.waitForSelector(".current .cm-content");
        assert.match(await page.locator("rag-status").innerText(), /project\/sub/);
        assert.equal(new URL(page.url()).hash, "#~/project/sub", "the folder, in place of the token");
    });
});
