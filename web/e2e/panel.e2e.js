// The app's window: its side panel, with files and the shell's variables.
import {test} from "node:test";
import assert from "node:assert/strict";
import {freed, startServer, openWindow, PIXEL, skip} from "./harness.js";

test("the side panel", {skip}, async (t) => {
    // A server with no desktop, so that files show here.
    const {url} = await startServer({env: {DISPLAY: "", WAYLAND_DISPLAY: "", WSL_DISTRO_NAME: ""}});
    const w = await openWindow(url);
    const {page} = w;
    const panel = page.locator("rag-panel");

    await t.test("shows a file, at its line, in its colors", async () => {
        await w.run("printf 'package main\\n\\nfunc main() {\\n}\\n' > main.go; echo main.go:3:1: oops");
        await w.front.locator("a.link.file").click();
        await panel.locator(".cm-activeLine", {hasText: "func main() {"}).waitFor();
        await panel.locator(".tok-keyword").first().waitFor();
        assert.equal(await panel.locator("h2").innerText(), "main.go");
        await panel.locator(".cm-content").click();
        await page.keyboard.type("no"); // it's to read
        assert.equal(await panel.locator(".cm-line").first().innerText(), "package main");
        await page.keyboard.press("Escape");
        assert.equal(await panel.count(), 0);
        assert.ok(await w.focused());
    });

    await t.test("a file's link has a menu, unless it's selected to copy", async () => {
        const link = w.front.locator("a.link.file");
        const items = () => page.locator("rag-menu:popover-open .item .text").allInnerTexts();
        await link.click({button: "right"});
        assert.deepEqual(await items(), ["Open in side panel", "Copy path"]);
        await page.getByRole("menuitem", {name: "Open in side panel"}).click();
        await panel.locator(".cm-activeLine", {hasText: "func main() {"}).waitFor();
        await page.getByRole("button", {name: "Close panel"}).click();

        await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
        await link.click({button: "right"});
        await page.getByRole("menuitem", {name: "Copy path"}).click();
        await page.waitForFunction(async () => /^\/.*\/main\.go$/.test(await navigator.clipboard.readText()), undefined, {timeout: 5000});

        /** Whether the browser's menu would open. */
        const browsers = () => link.evaluate((el) => el.dispatchEvent(new MouseEvent("contextmenu", {bubbles: true, cancelable: true})));
        await link.evaluate((el) => getSelection()?.selectAllChildren(el));
        assert.equal(await browsers(), true);
        await page.evaluate(() => getSelection()?.removeAllRanges());
        assert.equal(await browsers(), false);
        await page.keyboard.press("Escape");
    });

    await t.test("shows the shell's variables, and what a command changed", async () => {
        await w.run("a=1; b=2");
        await w.menu("Show variables");
        const names = panel.locator("dl").first().locator("dt");
        await names.first().waitFor();
        assert.deepEqual(await names.allInnerTexts(), ["a", "b"]);
        await w.run("a=3");
        await panel.locator(".changed", {hasText: "a"}).first().waitFor();
        assert.deepEqual(await panel.locator("dl").first().locator(".changed").allInnerTexts().then((t) => t.map((s) => s.replace(/\s+/, "="))), ["a=3"]);
        await panel.getByPlaceholder("Filter").fill("HOME=");
        assert.equal(await panel.locator(".variable dt", {hasText: /^HOME$/}).count(), 1);
    });

    const box = () => panel.boundingBox();

    await t.test("has files beside the variables, a tab each", async () => {
        await w.front.locator("a.link.file").first().click();
        const tabs = panel.getByRole("tab");
        await tabs.nth(1).waitFor();
        assert.deepEqual(await tabs.allInnerTexts(), ["Variables", "main.go"]);
        assert.equal(await panel.locator("rag-variables").isVisible(), false);
        await tabs.nth(0).click();
        assert.equal(await panel.locator("rag-variables").isVisible(), true);
        await w.front.locator("a.link.file").first().click(); // the same again
        assert.equal(await tabs.count(), 2);
        await page.getByRole("button", {name: "Close panel"}).click();
        assert.equal(await panel.locator("h2").innerText(), "Variables");
    });

    await t.test("is sized by its edge, which holds", async () => {
        const before = await box();
        await w.drag([before.x, 200], [before.x + 50, 200]);
        assert.equal((await box()).width, before.width - 50);
        assert.equal(await page.evaluate(() => localStorage.getItem("panel-width")), String(before.width - 50));
        await page.mouse.dblclick((await box()).x, 200);
        assert.equal((await box()).width, 380);
    });

    await t.test("is dragged to another side, or sent there by its menu", async () => {
        const right = await box();
        await w.drag([right.x + 60, right.y + 15], [400, 490]);
        const bottom = await box();
        assert.equal(bottom.width, 800);
        assert.equal(bottom.y + bottom.height, 500);
        await w.drag([300, bottom.y], [300, bottom.y - 30]);
        assert.equal((await box()).height, bottom.height + 30);
        await page.getByRole("button", {name: "Dock side"}).click();
        assert.equal(await page.getByRole("menuitemradio", {checked: true}).innerText(), "Dock at the bottom");
        await page.getByText("Dock left").click();
        assert.deepEqual([(await box()).x, (await box()).width], [0, 380]);
    });

    await t.test("is over the console in a narrow window, and shut by its edge", async () => {
        await page.setViewportSize({width: 420, height: 500});
        await page.waitForSelector("rag-panel.over");
        assert.equal((await box()).width, 380);
        await page.setViewportSize({width: 800, height: 500});
        await page.waitForSelector("rag-panel:not(.over)");
        const {width} = await box();
        await w.drag([width, 200], [60, 200]);
        assert.equal(await panel.count(), 0);
    });

    await t.test("shows a picture", async () => {
        await w.run(`echo ${PIXEL} | base64 -d > dot.png; printf '\\e]8;;file://%s/dot.png\\adot\\e]8;;\\a\\n' "$PWD"`);
        await w.front.locator("a.link.file", {hasText: "dot"}).click();
        await page.waitForFunction(() => /** @type {HTMLImageElement | null} */ (document.querySelector("rag-panel img[alt='dot.png']"))?.naturalWidth === 1);
        const src = await panel.locator("img").getAttribute("src");
        await panel.locator("img").click();
        await page.keyboard.press("Escape");
        assert.equal(await panel.count(), 0);
        assert.ok(await freed(page, src), "it's still in memory");
    });
});
