// The console on zsh, where it's installed.
import {test} from "node:test";
import assert from "node:assert/strict";
import {execFileSync} from "node:child_process";
import {startServer, open, skip} from "./harness.js";

const noZsh = (() => {
    try {
        execFileSync("zsh", ["--version"], {stdio: "ignore"});
        return false;
    } catch {
        return "zsh isn't installed";
    }
})();

test("zsh", {skip: skip || noZsh}, async (t) => {
    // By default, as the user's shell.
    const {url} = await startServer({env: {SHELL: "zsh"}});
    const c = await open(url);

    await t.test("runs commands, and says it's zsh", async () => {
        await c.run("a=(one two); print -l $a");
        assert.equal(await c.lastOutput(), "one\ntwo");
        assert.match(await c.page.locator("rag-status .shell").innerText(), /^zsh/);
    });

    await t.test("completes, with zsh's descriptions", async () => {
        await c.prompt.click();
        await c.page.keyboard.type("setopt extendedg");
        await c.press("Tab");
        await c.page.waitForFunction(() => /** @type {any} */ (document.querySelector("rag-console")).prompt.state.doc.toString().trim() === "setopt extendedglob");
        await c.press("Enter");
        await c.idle();
        await c.run("[[ aab == a#b ]] && echo set");
        assert.equal(await c.lastOutput(), "set");
    });

    await t.test("Ctrl-C ends a command, not the shell", async () => {
        await c.run("while :; do :; done", {wait: false});
        await c.page.waitForTimeout(300);
        await c.press("Control+c");
        await c.idle();
        await c.run("echo $?");
        assert.equal(await c.lastOutput(), "130");
    });
    assert.deepEqual(c.errors, []);
});
