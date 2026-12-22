// Output rendering: links, folding, the appearance.
import {test} from "node:test";
import assert from "node:assert/strict";
import {chmodSync, mkdirSync, readFileSync, writeFileSync, existsSync, rmSync} from "node:fs";
import {join} from "node:path";
import {tmpdir} from "node:os";
import {startServer, open, skip} from "./harness.js";

test("output", {skip}, async (t) => {
    // A stand-in for xdg-open, which writes down what it was asked to open.
    const bin = join(tmpdir(), `console-e2e-bin-${process.pid}`);
    mkdirSync(bin, {recursive: true});
    const opened = join(bin, "opened");
    writeFileSync(join(bin, "xdg-open"), `#!/bin/sh\necho "$@" >> '${opened}'\n`);
    chmodSync(join(bin, "xdg-open"), 0o755);
    // A display, so the server opens files rather than having them shown.
    const {url, dir} = await startServer({env: {PATH: `${bin}:${process.env.PATH}`, VISUAL: "", EDITOR: "", DISPLAY: ":0"}});
    const c = await open(url);

    await t.test("web links open in a new tab; unsafe ones don't link", async () => {
        await c.run(String.raw`printf '\e]8;;https://example.com/\e\\site\e]8;; \e]8;;javascript:alert(1)\a bad\e]8;;\a\n'`);
        const site = c.page.locator("a.link.web");
        assert.equal(await site.getAttribute("href"), "https://example.com/");
        assert.equal(await site.getAttribute("target"), "_blank");
        assert.equal(await c.page.locator(".link.dead").count(), 1);
    });

    await t.test("log records on stderr are as errors as their level says", async () => {
        await c.run(String.raw`printf '2026/12/17 19:20:01 main.go:82: Open http://localhost\n2026/12/17 19:20:02 ERROR it broke err=EOF\n' >&2`);
        const last = c.page.locator(".command").last();
        const lines = await last.locator(".cell.stderr .log").evaluateAll((els) => els.map((el) => [el.className, getComputedStyle(el).color]));
        const fg = await c.page.evaluate(() => getComputedStyle(document.querySelector(".cell.current") ?? document.body).color);
        assert.deepEqual(lines.map(([cls]) => cls), ["log", "log level-error"]);
        assert.equal(lines[0][1], fg, "an info record isn't red");
        assert.notEqual(lines[1][1], fg, "an error record is");
        assert.equal(await last.locator(".log-source").innerText(), "main.go:82");
        assert.equal(await last.locator(".log-key").innerText(), "err=");
    });

    await t.test("file links open through the server; programs don't", async () => {
        await c.run("touch 'a b.txt' && cp /bin/true prog && ls --hyperlink=always");
        await c.page.click("a.link.file >> text=a b.txt");
        await c.page.waitForFunction(() => document.querySelector("rag-status .notice")?.textContent.startsWith("Opening"));
        await c.page.click("a.link.file >> text=prog");
        await c.page.waitForFunction(() => document.querySelector("rag-status .notice")?.textContent.includes("program"));
        for (let i = 0; i < 20 && !existsSync(opened); i++) await c.page.waitForTimeout(50);
        assert.equal(readFileSync(opened, "utf8"), `${join(dir, "a b.txt")}\n`);
    });

    await t.test("file locations in output link to the file", async () => {
        rmSync(opened, {force: true});
        await c.run("touch notes.txt && echo 'notes.txt:3:1: note: here'");
        const link = c.page.locator(".command").last().locator("a.link.file");
        assert.equal(await link.innerText(), "notes.txt:3:1");
        await link.click();
        await c.page.waitForFunction(() => document.querySelector("rag-status .notice")?.textContent.startsWith("Opening notes.txt:3:1"));
        // No editor here, so it opens as any file does.
        for (let i = 0; i < 20 && !existsSync(opened); i++) await c.page.waitForTimeout(50);
        assert.equal(readFileSync(opened, "utf8"), `${join(dir, "notes.txt")}\n`);
    });

    await t.test("long output folds, and single lines don't", async () => {
        await c.run("seq 20");
        const cmd = c.page.locator(".command").last();
        await cmd.locator(".cell.foldable > .gutter").click();
        assert.equal(await cmd.locator(".expand").isVisible(), true);
        await cmd.locator(".expand").click();
        await c.run("echo one line");
        assert.equal(await c.page.locator(".command").last().locator(".cell.foldable").count(), 0);
        assert.equal(await c.page.locator(".expand:visible").count(), 0);
    });

    await t.test("output that gets shorter, then longer, is followed still, after a click", async () => {
        await c.run("seq 100");
        await c.prompt.click();
        const [following, below] = await c.eval((el) => {
            const cells = /** @type {HTMLElement} */ (el.scroller.cells);
            const output = /** @type {HTMLElement} */ ([...el.querySelectorAll(".command")].at(-1));
            output.style.marginBottom = "-200px";
            void cells.scrollTop; // laid out: the browser takes the view up to the end
            output.style.marginBottom = "300px";
            el.scroller.follow();
            const at = [el.scroller.following, cells.scrollHeight - cells.scrollTop - cells.clientHeight];
            output.style.marginBottom = "";
            return at;
        });
        assert.equal(following, true);
        assert.ok(below < 2, `${below} px from the end`);
    });

    await t.test("output just as the user scrolls up doesn't take the view back", async () => {
        await c.run("seq 100");
        const [was, now] = await c.eval((el) => {
            const cells = /** @type {HTMLElement} */ (el.scroller.cells);
            const was = cells.scrollTop;
            cells.dispatchEvent(new WheelEvent("wheel"));
            cells.scrollTop -= 300;
            el.scroller.follow(); // before the scroll event
            return [was, cells.scrollTop];
        });
        assert.equal(now, was - 300);
        await c.press("Control+l");
        await c.press("Control+l");
        assert.equal(await c.eval((el) => el.scroller.following), true);
    });

    await t.test("Ctrl-L in stages: to the prompt, to the end, then clear", async () => {
        for (let i = 0; i < 3; i++) await c.run("seq 30");
        const promptTop = () => c.page.evaluate(() => {
            const cells = document.querySelector(".cells");
            return Math.round(document.querySelector(".cell.current").getBoundingClientRect().top - cells.getBoundingClientRect().top);
        });
        const scrollTop = () => c.page.locator(".cells").evaluate((el) => el.scrollTop);
        const usual = await promptTop();
        // Scrolled up, with a command selected: the prompt is held at the bottom.
        await c.page.mouse.move(400, 200);
        await c.page.mouse.wheel(0, -600);
        await c.page.waitForFunction(() => document.querySelector(".cell.current.stuck"));
        await c.press("Control+ArrowUp");
        await c.page.mouse.wheel(0, -300);
        await c.page.waitForTimeout(200);
        const was = await scrollTop();
        await c.press("Control+l"); // to the prompt, the view left where it is
        assert.equal(await c.selected(), null);
        assert.ok(await c.eval((el) => el.prompt.hasFocus));
        assert.equal(await scrollTop(), was);
        await c.press("Control+l"); // to the end
        assert.ok(Math.abs(await promptTop() - usual) <= 1, "in its usual place");
        await c.press("Control+l"); // clear
        assert.ok(Math.abs(await promptTop()) <= 1);
        // Folding output above keeps it there.
        await c.page.locator(".command").last().locator(".cell.foldable > .gutter").click();
        await c.page.mouse.wheel(0, 4000);
        await c.page.waitForTimeout(200);
        assert.ok(Math.abs(await promptTop()) <= 1, "not scrolled above the view");
        await c.run("echo after");
        assert.ok(await promptTop() > 0, "output fills the view below it, as before");
        // Scrolled up from there, Ctrl-L goes to the end as usual, not where it was cleared.
        await c.page.mouse.wheel(0, -600);
        await c.page.waitForFunction(() => document.querySelector(".cell.current.stuck"));
        await c.prompt.click();
        await c.press("Control+l");
        assert.ok(Math.abs(await promptTop() - usual) <= 1, "in its usual place again");
        await c.run("seq 50");
        await c.run("clear");
        await c.page.waitForTimeout(200);
        assert.ok(Math.abs(await promptTop()) <= 1, "the clear command does too");
    });

    assert.deepEqual(c.errors, []);
});

test("follows the system's appearance", {skip}, async () => {
    const {url} = await startServer();
    for (const [colorScheme, bg] of [["light", "rgb(255, 255, 255)"], ["dark", "rgb(30, 30, 30)"]]) {
        const c = await open(url, {colorScheme: /** @type {"light" | "dark"} */ (colorScheme)});
        assert.equal(await c.page.evaluate(() => getComputedStyle(document.body).backgroundColor), bg);
        await c.page.close();
    }
});
