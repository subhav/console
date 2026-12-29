// Files shown in a window of their own, where the server has no desktop to
// open them on, as over ssh.
import {test} from "node:test";
import assert from "node:assert/strict";
import {existsSync} from "node:fs";
import {freed, startServer, open, skip, PIXEL} from "./harness.js";

// Linux says it has a desktop by its display; WSL always has Windows'.
const why = skip || (process.platform !== "linux" || existsSync("/proc/sys/fs/binfmt_misc/WSLInterop")) && "only Linux, outside WSL, has no desktop without a display";

test("files without a desktop", {skip: why}, async (t) => {
    const {url} = await startServer({env: {DISPLAY: "", WAYLAND_DISPLAY: "", WSL_DISTRO_NAME: ""}});
    const c = await open(url);

    /**
     * Clicks the last command's file link, and waits for the file to show.
     * @returns {Promise<import("playwright").Page>}
     */
    const show = async () => {
        const link = c.last.locator("a.link.file");
        const [win] = await Promise.all([c.page.waitForEvent("popup"), link.click()]);
        await win.waitForFunction(() => !document.querySelector("main")?.textContent?.startsWith("Loading"));
        return win;
    };

    await t.test("a location shows the file, at its line and column", async () => {
        await c.run("seq 100 > nums.txt && echo 'nums.txt:42:2: note: here'");
        const win = await show();
        assert.equal(await win.locator(".line").count(), 100);
        assert.equal(await win.locator(".line.at").innerText(), "42");
        assert.equal(await win.locator(".col").innerText(), "2");
        assert.equal(await win.title(), "nums.txt:42");
        await win.close();
    });

    await t.test("in a browser's tab, it's a tab beside it", async () => {
        await c.page.evaluate(() => {
            const open = window.open;
            window.open = (...args) => ((window.opened = args), open.apply(window, args));
        });
        await c.run("echo 'nums.txt:1: here'");
        (await show()).close();
        assert.deepEqual(await c.page.evaluate(() => window.opened), ["", "_blank"]);
    });

    await t.test("a picture is shown", async () => {
        // As big as they may be: after its end, whatever's there is passed over.
        await c.run(`(echo ${PIXEL} | base64 -d; head -c 4100000 /dev/zero) > dot.png && echo 'dot.png:1: here'`);
        const win = await show();
        await win.waitForFunction(() => document.querySelector("img")?.naturalWidth === 1);
        const src = await win.locator("img").getAttribute("src");
        assert.ok(!await freed(c.page, src));
        await win.close();
        assert.ok(await freed(c.page, src), "it's still in memory");
    });

    await t.test("what's neither isn't shown", async () => {
        await c.run(String.raw`printf '\0\1' > bin.dat && echo 'bin.dat:1: here'`);
        const win = await show();
        assert.match(await win.locator("main").innerText(), /isn't text or a picture/);
        await win.close();
    });
});
