// What man pages say of completions, an experiment.
import {test} from "node:test";
import assert from "node:assert/strict";
import {writeFileSync} from "node:fs";
import {join} from "node:path";
import {startServer, openWindow, tempDir} from "./harness.js";

test("man pages in completion", async (t) => {
    const bin = tempDir("bin");
    writeFileSync(join(bin, "man"), `#!/bin/sh
[ "$2" = pack ] || exit 16
cat <<'.'
PACK(1)

OPTIONS
       --extract
              Takes files out.

       --exclude=PATTERN
              Leaves out files like PATTERN.
.
`, {mode: 0o755});
    const list = ".cm-tooltip-autocomplete";
    /** @param {string[]} experiments */
    const complete = async (experiments) => {
        const w = await openWindow((await startServer({bin, settings: {experiments}})).url);
        await w.run("complete -W '--exclude --extract --extra' pack");
        await w.page.keyboard.type("pack --ex");
        await w.page.keyboard.press("Tab");
        await w.page.locator(`${list} li`).nth(2).waitFor();
        await w.page.waitForTimeout(100); // CodeMirror's keys wait a moment, lest one was meant for before
        return w.page;
    };

    await t.test("F1 shows what they say, as the selection moves, and hides it", async () => {
        const page = await complete(["manual"]);
        const box = page.locator(`${list} .explained`);
        assert.equal(await box.count(), 0);
        await page.keyboard.press("F1");
        await box.getByText("Leaves out files like PATTERN.").waitFor();
        assert.equal(await box.innerText(), "--exclude=PATTERN\nLeaves out files like PATTERN.\npack(1)");
        await box.click();
        await page.keyboard.press("ArrowDown");
        await box.getByText("Nothing in the man pages").waitFor();
        await page.keyboard.press("ArrowDown");
        await box.getByText("Takes files out.").waitFor();
        await page.keyboard.press("F1");
        await box.waitFor({state: "detached"});
        assert.equal(await page.locator(`${list} [aria-selected] .cm-completionLabel`).innerText(), "--extract");
    });

    await t.test("and at the prompt, of the word at the cursor, or before it", async () => {
        const w = await openWindow((await startServer({bin, settings: {experiments: ["manual"]}})).url);
        const box = w.page.locator(".explained");
        const {keyboard} = w.page;
        await keyboard.press("F1"); // of nothing
        await keyboard.type("echo a|pack --exclude=b ");
        await keyboard.press("F1");
        await box.getByText("Leaves out files like PATTERN.").waitFor();
        await keyboard.press("F1");
        await box.waitFor({state: "detached"});
        await keyboard.type("--extract");
        await keyboard.press("ArrowLeft");
        await keyboard.press("F1");
        await box.getByText("Takes files out.").waitFor();
        await keyboard.press("Escape");
        await box.waitFor({state: "detached"});
        await keyboard.press("F1");
        await box.waitFor();
        await keyboard.type("s");
        await box.waitFor({state: "detached"});
        assert.equal(await w.page.evaluate(() => document.activeElement?.classList.contains("cm-content")), true);
    });

    await t.test("but not unless it's being tried", async () => {
        const page = await complete([]);
        await page.keyboard.press("F1");
        await page.waitForTimeout(300);
        assert.equal(await page.locator(`${list} .explained`).count(), 0);
    });
});
