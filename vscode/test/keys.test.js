// Keys, the clipboard and the focus, between the console and VS Code.
import {test, after} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {launch, setUp, skip, until} from "./harness.js";

test("in the panel", {skip}, async (t) => {
    const at = setUp();
    const c = await launch(at);
    after(() => c.close());
    const p = await c.panel();
    const focused = () => until("the console has the focus", () => p.focused());
    /** Back to the console: VS Code leaves the focus in its editor area after the palette. */
    const back = async () => {
        await p.press("Control+Alt+`");
        await focused();
    };

    /** Open, and with the focus, which it takes a little later: until then, Escape would be the console's. */
    const palette = () => until("the palette", async () => await c.shows("palette") && !await p.focused());

    await t.test("opens with the focus at the prompt", focused);

    await t.test("Ctrl-Alt-` closes it, and opens it again", async () => {
        await p.press("Control+Alt+`");
        await until("closed", () => c.shows("panel"), (v) => !v);
        await c.page.waitForTimeout(200);
        await back();
        assert.ok(await c.shows("panel"));
    });

    await p.run("seq 3");
    await p.run("seq 60");

    await t.test("the shell's and text's keys are the console's", async () => {
        const selected = () => p.eval((el) => el.selection.selected?.input ?? "");
        await p.press("Control+k");
        assert.equal(await selected(), "seq 60");
        await p.press("Control+j");
        assert.equal(await selected(), "");
        await p.press("Control+f");
        await p.frame.locator(".find").waitFor();
        await p.press("Escape");
        await p.press("Control+r");
        await p.frame.locator(".cm-tooltip-autocomplete").waitFor();
        assert.ok(!await c.shows("palette"), "not Open Recent");
        await p.press("Escape");
        await c.page.keyboard.type("ls sr");
        await p.press("Tab");
        await until("completed", () => p.doc(), (d) => d === "ls src/");
        await p.press("Control+c");
        assert.equal(await p.doc(), "");
        assert.ok(await c.shows("panel"), "Ctrl-J didn't close it");
    });

    await t.test("Alt-Left goes back a folder, not an editor", async () => {
        await p.run("cd src");
        await p.run("cd ..");
        await p.press("Alt+ArrowLeft");
        await until("in src", () => c.status(), (s) => s.endsWith("~/project/src"));
        await p.press("Alt+ArrowRight");
    });

    await t.test("Ctrl-C interrupts", async () => {
        await p.run("sleep 30", {wait: false});
        await until("running", () => p.eval((el) => Boolean(el.session.running)));
        await p.press("Control+c");
        await p.idle();
    });

    await t.test("editing, once: undo, cut, copy and paste", async () => {
        await c.page.keyboard.type("abc");
        await p.press("Control+a");
        await p.press("Control+x");
        await until("cut", () => p.doc(), (d) => d === "");
        assert.equal(await c.copied(), "abc");
        await p.press("Control+z");
        assert.equal(await p.doc(), "abc");
        await p.press("End");
        for (const [key, doc] of [["Control+v", "abcabc"], ["Control+Shift+V", "abcabcabc"]]) {
            await p.press(key);
            await until(key, () => p.doc(), (d) => d === doc);
        }
        await p.press("Control+c");
    });

    await t.test("copies output, and commands", async () => {
        await p.run("echo hello world");
        await p.frame.locator(".command").last().locator(".stdout > .body").dblclick({position: {x: 5, y: 8}});
        await p.press("Control+c");
        await until("copied", () => c.copied(), (s) => s === "hello");
        await p.prompt.click();
        await p.press("Control+k");
        await p.press("Control+Shift+C");
        await until("copied", () => c.copied(), (s) => s === "$ echo hello world\nhello world\n");
        await until("said so", () => c.status(), (s) => s.includes("Copied"));
        await p.press("Escape");
    });

    await t.test("pastes a password", async () => {
        await c.copy("pw1");
        await p.run("read -s x; echo got $x", {wait: false});
        await p.frame.locator(".secret-input").waitFor();
        await p.press("Control+v");
        await until("pasted", () => p.frame.locator(".secret-input").inputValue(), (v) => v === "pw1");
        await p.press("Enter");
        await p.idle();
        assert.equal(await p.lastOutput(), "got pw1");
    });

    await t.test("vim gets plain Ctrl keys, and VS Code Ctrl-Shift", async () => {
        await p.run("vim -u NONE -N src/main.py", {wait: false});
        await p.frame.locator(".screen .xterm-screen").waitFor();
        await c.page.keyboard.type("Goth");
        await p.press("Control+n"); // vim completes it
        await p.press("Control+w"); // and deletes it: VS Code doesn't close anything
        await c.copy("pasted");
        await p.press("Control+Shift+V");
        // VS Code gives it a little later: what's pressed at once may come first.
        await until("pasted", () => p.frame.locator(".screen").innerText(), (v) => v.includes("pasted"));
        await p.press("Escape");
        await p.press("Control+Shift+P");
        await palette();
        await p.press("Escape");
        await until("closed", () => c.shows("palette"), (v) => !v);
        await back();
        await c.page.keyboard.type(":wq\n");
        await p.idle();
        assert.equal(readFileSync(`${at.folder}/src/main.py`, "utf8"), "one\ntwo\nthree = 3\nfour\npasted\n");
    });

    await t.test("window and file keys are VS Code's", async () => {
        for (const key of ["Control+p", "Control+Shift+P", "F1"]) {
            await p.press(key);
            await palette();
            await p.press("Escape");
            await until("closed", () => c.shows("palette"), (v) => !v);
            await back();
        }
        await p.press("Control+b");
        await until("no side bar", () => c.page.locator(".part.sidebar").isVisible(), (v) => !v);
        await p.press("Control+b");
        await p.press("Control+n");
        await until("a new file", () => c.tabs(), (all) => all.join() === "Untitled-1*");
    });
});
