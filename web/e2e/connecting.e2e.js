// The window opens while the app connects, and says so, and why it can't.
import {test} from "node:test";
import assert from "node:assert/strict";
import {mkdtempSync, writeFileSync, rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {startServer, open, skip} from "./harness.js";

test("connecting", {skip}, async () => {
    // An ssh that fails, as a network does, while there's a file saying
    // to; else runs the command here, in the home directory, as ssh would
    // there.
    const bin = mkdtempSync(join(tmpdir(), "console-e2e-ssh-"));
    const fail = join(bin, "fail");
    writeFileSync(fail, "");
    writeFileSync(join(bin, "ssh"), `#!/bin/sh
if [ -e ${fail} ]; then sleep 0.5; echo 'client_loop: send disconnect: Connection reset' >&2; exit 255; fi
[ "$1" = -C ] && shift
cd && exec sh -c "$2"
`, {mode: 0o755});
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
