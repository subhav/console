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
    const {url, dir} = await startServer({env: {PATH: `${bin}:${process.env.PATH}`, VISUAL: "", EDITOR: ""}});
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

// Block elements from another font take the console font's width, so a
// bar as wide as the terminal fits on one line.
test("block characters are as wide as the font's", {skip}, async () => {
    const {url} = await startServer();
    const c = await open(url);
    const widths = await c.page.evaluate(async () => {
        document.documentElement.style.setProperty("--mono", '"Console Blocks", "Liberation Mono", monospace');
        await (await import("/src/fonts.js")).matchBlocks();
        await document.fonts.ready;
        /** @param {string} s */
        const width = (s) => {
            const e = document.createElement("span");
            e.style.cssText = "font: 13px var(--mono); white-space: pre; position: absolute";
            e.textContent = s.repeat(100);
            document.body.append(e);
            const w = e.getBoundingClientRect().width / 100;
            e.remove();
            return w;
        };
        return Object.fromEntries(["0", "█", "▉", "▏", "─", "╭"].map((ch) => [ch, width(ch)]));
    });
    // Never wider, and narrower only by a hair.
    for (const [ch, w] of Object.entries(widths)) assert.ok(w <= widths["0"] && w > widths["0"] * 0.995, `${ch}: ${w} vs ${widths["0"]}`);
});
