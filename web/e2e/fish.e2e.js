// The console on fish, where it's installed: $FISH, or fish on $PATH.
import {test} from "node:test";
import assert from "node:assert/strict";
import {execFileSync} from "node:child_process";
import {startServer, open, skip} from "./harness.js";

const fish = process.env.FISH || "fish";
const noFish = (() => {
    try {
        execFileSync(fish, ["--version"], {stdio: "ignore"});
        return false;
    } catch {
        return "fish isn't installed";
    }
})();

test("fish", {skip: skip || noFish}, async (t) => {
    const {url} = await startServer({args: ["web", "-addr", "127.0.0.1:0", "-shell", fish]});
    const c = await open(url);
    const clear = () => c.eval((el) => el.prompt.dispatch({changes: {from: 0, to: el.prompt.state.doc.length}}));

    await t.test("runs commands, and says it's fish", async () => {
        await c.run("set greeting hello; echo $greeting");
        assert.equal(await c.lastOutput(), "hello");
        // Shift-Enter for a new line; Enter runs it.
        await c.prompt.click();
        for (const line of ["for f in a b", "    echo item $f"]) {
            await c.page.keyboard.type(line);
            await c.press("Shift+Enter");
        }
        await c.page.keyboard.type("end");
        await c.press("Enter");
        await c.idle();
        assert.equal(await c.lastOutput(), "item a\nitem b");
        assert.match(await c.page.locator("rag-status .shell").innerText(), /^fish/);
    });

    await t.test("an error is what stands out, not the console's part of its stack trace", async () => {
        await c.run("function mine; nosuchcmd; end");
        await c.run("mine");
        const lines = await c.page.evaluate(() => [...[...document.querySelectorAll(".command")].at(-1).querySelectorAll(".cell.stderr .line")]
            .map((el) => ({text: el.textContent, quiet: Boolean(el.querySelector(".level-debug"))})));
        const text = lines.map((l) => l.text).join("\n");
        assert.match(text, /Unknown command: nosuchcmd/);
        assert.match(text, /in function 'mine'/);
        assert.match(text, /__rc_run/, "it's all there");
        for (const l of lines) assert.equal(l.quiet, /__rc_|server\.fish/.test(l.text), l.text);
    });

    await t.test("Tab completes with fish's quoting and descriptions", async () => {
        await c.run("mkdir 'some dir'");
        await c.prompt.click();
        await c.page.keyboard.type("cd so");
        await c.press("Tab");
        await c.page.waitForFunction(() => document.querySelector("rag-console").prompt.state.doc.toString() !== "cd so");
        assert.equal(await c.doc(), "cd some\\ dir/");
        await clear();

        await c.page.keyboard.type("ls --c");
        await c.press("Tab");
        const detail = c.page.locator(".cm-tooltip-autocomplete .cm-completionDetail").first();
        await detail.waitFor();
        assert.notEqual(await detail.innerText(), "");
        await c.press("Escape");
        await clear();
    });

    await t.test("a new session has fish's history", async () => {
        // Fish stamps an entry to the nearest second, and a fish started
        // before that stamp takes it for another, newer session's: so a
        // second on, and again if that wasn't enough under load.
        for (let i = 0; ; i++) {
            await c.page.waitForTimeout(1000);
            // A reload attaches to the session it had: not this time.
            await c.page.evaluate(() => sessionStorage.removeItem("session"));
            await c.page.reload();
            await c.page.waitForFunction(() => document.querySelector("rag-console")?.session.history.length > 0);
            const last = await c.page.evaluate(() => document.querySelector("rag-console").session.history.at(-1));
            if (last === "mkdir 'some dir'" || i === 4) break;
        }
        await c.prompt.click();
        await c.press("ArrowUp");
        assert.equal(await c.doc(), "mkdir 'some dir'");
        await clear();
    });

    await t.test("suggests from history, as fish does; End or → takes it", async () => {
        await c.prompt.click();
        await c.page.keyboard.type("set gr");
        const suggestion = c.page.locator(".cm-suggestion");
        await suggestion.waitFor();
        assert.equal(await suggestion.innerText(), "eeting hello; echo $greeting");
        await c.press("Control+ArrowRight");
        assert.equal(await c.doc(), "set greeting");
        await c.press("End");
        assert.equal(await c.doc(), "set greeting hello; echo $greeting");
        assert.equal(await suggestion.count(), 0);
        // Not in the middle of the line: → moves.
        await c.press("Home");
        await c.press("ArrowRight");
        assert.equal(await c.doc(), "set greeting hello; echo $greeting");
        await clear();
        // Ctrl-E and Ctrl-F take it too; with none, Ctrl-F finds.
        for (const key of ["Control+e", "Control+f"]) {
            await c.page.keyboard.type("set gr");
            await suggestion.waitFor();
            await c.press(key);
            assert.equal(await c.doc(), "set greeting hello; echo $greeting", key);
            await clear();
        }
        await c.press("Control+f");
        assert.equal(await c.eval((el) => el.finder.open), true);
        await c.press("Escape");
    });

    await t.test("a suggestion of several lines fills the room below the prompt", async () => {
        for (let i = 0; i < 3; i++) await c.run("seq 30");
        await c.prompt.click();
        await c.press("Control+l");
        const promptTop = () => c.page.evaluate(() => {
            const cells = document.querySelector(".cells");
            return Math.round(document.querySelector(".cell.current").getBoundingClientRect().top - cells.getBoundingClientRect().top);
        });
        assert.ok(Math.abs(await promptTop()) <= 1);
        await c.page.keyboard.type("for f");
        await c.page.locator(".cm-suggestion").waitFor();
        await c.page.waitForTimeout(100);
        assert.ok(Math.abs(await promptTop()) <= 1, "not pushed up");
        await clear();
    });
});
