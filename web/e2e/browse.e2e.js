// $BROWSER: a program on the shell's host opens a web page in the user's
// browser, on their machine.
import {test} from "node:test";
import assert from "node:assert/strict";
import {existsSync, readFileSync} from "node:fs";
import {join} from "node:path";
import {startServer, startApp, open, skip} from "./harness.js";

const page = "https://example.com/login?code=1;2";

test("$BROWSER", {skip}, async (t) => {
    await t.test("in a browser's tab, which opens it", async () => {
        const {url} = await startServer();
        const c = await open(url);
        const popup = c.page.context().waitForEvent("page");
        await c.run(`"$BROWSER" '${page}'`);
        assert.equal((await popup).url(), page);
        const note = c.page.locator(".command").last().locator(".cell.info");
        assert.equal(await note.innerText(), `Opened in your browser: ${page}`);
        assert.equal(await note.locator("a.link.web").getAttribute("href"), page);
        assert.deepEqual(c.errors, []);
    });

    await t.test("in the app's window, which asks the app to open it", async () => {
        const {url, bin} = await startApp();
        const c = await open(url);
        await c.run(`"$BROWSER" '${page}'`);
        const opened = join(bin, "opened");
        for (let i = 0; i < 50 && !existsSync(opened); i++) await new Promise((r) => setTimeout(r, 20));
        assert.equal(readFileSync(opened, "utf8"), `${page}\n`);
        await c.page.close();
    });
});
