// App mode (-app): the server opens its own window, and lives only as long
// as a window is open.
import {test} from "node:test";
import assert from "node:assert/strict";
import {mkdtempSync, writeFileSync, readFileSync, existsSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {startServer, open, skip} from "./harness.js";

test("app mode", {skip}, async (t) => {
    // A browser that only says how it was asked to open.
    const bin = mkdtempSync(join(tmpdir(), "console-e2e-bin-"));
    const asked = join(bin, "asked");
    writeFileSync(join(bin, "google-chrome"), `#!/bin/sh\nprintf '%s\\n' "$@" > ${asked}\n`, {mode: 0o755});
    const env = {PATH: `${bin}:${process.env.PATH}`, WSL_DISTRO_NAME: ""};
    const {proc} = await startServer({env, args: ["-app"]});
    const exited = new Promise((resolve) => proc.on("exit", (code) => resolve(code)));

    await t.test("opens a Chromium browser in app mode", async () => {
        for (let i = 0; i < 50 && !existsSync(asked); i++) await new Promise((r) => setTimeout(r, 20));
        const args = readFileSync(asked, "utf8").trim().split("\n");
        assert.equal(args.length, 1);
        assert.match(args[0], /^--app=http:\/\/127\.0\.0\.1:\d+\/#token=\w+$/);
    });

    await t.test("survives a reload, and exits once its window closes", async () => {
        const url = readFileSync(asked, "utf8").trim().slice("--app=".length);
        const c = await open(url);
        await c.run("echo hi");
        await c.page.reload();
        await c.page.waitForTimeout(4000); // longer than the 3s a reload gets
        assert.equal(proc.exitCode, null, "still running");
        await c.page.waitForSelector(".cell.current .cm-content");
        await c.page.close();
        const code = await Promise.race([exited, new Promise((r) => setTimeout(() => r("still running"), 6000))]);
        assert.equal(code, 0);
    });
});
