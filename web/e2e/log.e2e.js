// A reference to what was run, for a coding agent on the shell's host.
import {test} from "node:test";
import assert from "node:assert/strict";
import {execFileSync} from "node:child_process";
import {startServer, openWindow, skip} from "./harness.js";

test("a reference for an agent", {skip}, async (t) => {
    const {url, dir, env} = await startServer();
    const w = await openWindow(url);
    await w.page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    /** Runs what a reference says to, as an agent would. */
    const read = async (/** @type {RegExp} */ reference) => {
        const copied = await w.page.waitForFunction((r) => navigator.clipboard.readText().then((t) => t.match(r)?.[1]), reference);
        return execFileSync("sh", ["-c", String(await copied.jsonValue())], {env, encoding: "utf8"});
    };
    const refer = async () => {
        await w.front.locator(".command").last().hover();
        await w.front.getByRole("button", {name: "Ask an agent about this"}).last().click();
        await w.page.getByRole("menuitem", {name: "Copy for an agent"}).click();
    };

    await t.test("to a command", async () => {
        await w.run("echo no; false");
        await refer();
        assert.match(await read(/^Output of `echo no; false`: `(.* log .*\/\d+)`$/), new RegExp(`^In ${dir}, \\d+s ago; exit 1:\n\n\\$ echo no; false\nno\n$`));
    });

    await t.test("to one that's running", async () => {
        await w.start("echo so far; sleep 20");
        await w.front.getByText("so far", {exact: true}).waitFor();
        await refer();
        assert.match(await read(/^Output of `echo so far; sleep 20`: `(.*)`$/), /; running:\n\n.*\nso far\n$/);
        await w.press("Control+c");
        await w.idle();
    });

    await t.test("to the session", async () => {
        await w.press("Control+Shift+P");
        await w.type("for an agent");
        await w.press("Enter");
        assert.deepEqual((await read(/^What I ran: `(.*)`$/)).match(/exit.*/g)?.map((l) => l.replace(/ +\S+ ago +\S+ +/, ": ")), ["exit 1: echo no; false", "exit 130: echo so far; sleep 20"]);
    });
});
