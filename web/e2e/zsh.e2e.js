// The console on zsh, where it's installed.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skipWithout} from "./harness.js";

test("zsh", {skip: skipWithout("zsh")}, async (t) => {
    // By default, as the user's shell.
    const {url} = await startServer({env: {SHELL: "zsh"}});
    const c = await open(url);

    await t.test("runs commands, and says it's zsh", async () => {
        await c.run("a=(one two); print -l $a");
        assert.equal(await c.output(), "one\ntwo");
        assert.match(await c.page.locator("rag-status .shell").innerText(), /^zsh/);
    });

    await t.test("completes, with zsh's descriptions", async () => {
        await c.prompt.click();
        await c.type("setopt extendedg");
        await c.press("Tab");
        await c.when((el) => el.prompt.state.doc.toString().trim() === "setopt extendedglob");
        await c.press("Enter");
        await c.idle();
        await c.run("[[ aab == a#b ]] && echo set");
        assert.equal(await c.output(), "set");
    });
});
