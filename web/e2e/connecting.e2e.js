// The window opens while the app connects, and says so, and why it can't.
import {test} from "node:test";
import assert from "node:assert/strict";
import {writeFileSync, rmSync} from "node:fs";
import {startServer, open, fakeSSH, skip} from "./harness.js";

test("connecting", {skip}, async () => {
    const {bin, fail} = fakeSSH();
    writeFileSync(fail, "");
    const {url} = await startServer({env: {PATH: `${bin}:${process.env.PATH}`}, args: ["web", "-addr", "127.0.0.1:0", "-ssh", "devbox"]});
    const c = await open(url, {started: false});
    const starting = c.page.locator(".starting");
    await starting.getByText("Connecting to devbox…").waitFor();
    assert.equal(await c.page.locator(".current").count(), 0, "no console yet");
    await starting.locator(".problem").getByText("Connection reset").waitFor();
    await starting.getByText("Trying again…").waitFor();

    rmSync(fail);
    await c.page.waitForSelector(".current .cm-content", {timeout: 20_000});
    assert.equal(await starting.count(), 0);
    assert.ok(await c.page.evaluate(() => document.activeElement?.classList.contains("cm-content")), "the prompt has the focus");
    await c.run("echo hi");
    assert.equal(await c.lastOutput(), "hi");
    assert.deepEqual(c.errors, []);
});
