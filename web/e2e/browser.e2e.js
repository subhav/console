// The page in a browser's tab: its address is the shell's folder, and its
// back and forward go through them; and what it says once its shell is gone.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

/** @param {import("./harness.js").Console} c */
function addressOf(c) {
    const {page} = c;
    page.setDefaultTimeout(6000);
    return {
        /** Waits till the shell is in a folder, and the address says so. @param {string} dir */
        at: (dir) => page.waitForFunction((dir) => {
            const {session} = /** @type {any} */ (document.querySelector("rag-console"));
            return session.short(session.dir) === dir && !session.running && decodeURIComponent(location.hash) === `#${dir}`;
        }, dir),
        back: () => page.evaluate(() => history.back()),
        forward: () => page.evaluate(() => history.forward()),
        commands: () => c.eval((el) => el.session.commandList.length),
    };
}

test("a browser's address is the folder", {skip}, async (t) => {
    const {url} = await startServer();
    const c = await open(url);
    const {page} = c;
    const {at, back, forward, commands} = addressOf(c);
    await at("~/project");

    await t.test("back and forward go to folders, and aren't commands", async () => {
        await c.run("mkdir -p 'a & b #1' other/deep");
        await c.run("cd 'a & b #1'");
        await at("~/project/a & b #1");
        assert.equal(new URL(page.url()).hash, "#~/project/a%20%26%20b%20%231");
        await c.run("cd ../other");
        await at("~/project/other");
        const ran = await commands();
        await back();
        await at("~/project/a & b #1");
        await back();
        await at("~/project");
        await forward();
        await at("~/project/a & b #1");
        assert.equal(await commands(), ran);
        await forward();
        await at("~/project/other");
    });

    await t.test("two at once go to the last", async () => {
        await page.evaluate(() => {
            history.back();
            setTimeout(() => history.back());
        });
        await at("~/project");
        await page.evaluate(() => history.go(2));
        await at("~/project/other");
    });

    await t.test("Alt-Left, on an empty line, is back", async () => {
        await c.prompt.click();
        await c.press("Alt+ArrowLeft");
        await at("~/project/a & b #1");
        await c.press("Alt+ArrowRight");
        await at("~/project/other");
    });

    await t.test("one typed there", async () => {
        await page.evaluate(() => (location.hash = "#~/project/other/deep"));
        await at("~/project/other/deep");
        await back();
        await at("~/project/other");
    });

    await t.test("comes back, if the shell can't go there", async () => {
        await page.evaluate(() => (location.hash = "#~/nowhere"));
        await page.locator("rag-toast.shown").waitFor();
        await at("~/project/other");
        await c.run("sleep 100", {wait: false});
        await back();
        await page.locator("rag-toast.shown", {hasText: "while a command runs"}).waitFor();
        await page.waitForFunction(() => location.hash === "#~/project/other");
        await c.press("Control+c");
        await c.idle();
        await back();
        await at("~/project/a & b #1");
    });

    await t.test("through a reload, which attaches to the shell again", async () => {
        await page.reload();
        await page.waitForSelector(".current .cm-content");
        await at("~/project/a & b #1");
        await back();
        await at("~/project");
        await forward();
        await at("~/project/a & b #1");
        assert.deepEqual(c.errors, []);
    });

    /** Asks for a new shell, which opens in another tab. */
    const newShell = async () => {
        const opened = page.context().waitForEvent("page");
        await page.getByRole("button", {name: "New shell"}).click();
        const another = await opened;
        await another.waitForSelector(".current .cm-content");
        return another;
    };

    await t.test("detached, it offers the session again, or another shell", async () => {
        const id = await c.eval((el) => el.session.id);
        const detach = async () => {
            await c.press("Control+Shift+P");
            await page.locator("rag-picker .choice", {hasText: "Detach session"}).click();
            await page.getByText("Detached: the session is still running.").waitFor();
        };
        await detach();
        await page.getByRole("button", {name: "Reattach"}).click();
        await page.waitForSelector(".current .cm-content");
        assert.equal(await c.eval((el) => el.session.id), id);
        assert.equal(await page.locator("rag-left").count(), 0);
        await detach();
        // Another shell is in a tab of its own: this one is still for that.
        const another = await newShell();
        await another.waitForFunction(() => location.hash === "#~/project/a%20%26%20b%20%231");
        assert.notEqual(await another.locator("rag-console").evaluate((/** @type {any} */ el) => el.session.id), id);
        await another.waitForFunction(() => document.querySelector("rag-status button")?.textContent?.includes("1 detached"));
        await page.getByRole("button", {name: "Reattach"}).click();
        await page.waitForSelector(".current .cm-content");
        assert.equal(await c.eval((el) => el.session.id), id);
    });

    await t.test("exited, where the browser won't close it, it offers another", async () => {
        await c.run("exit 0", {wait: false});
        await page.getByText("Shell exited.").waitFor();
        await newShell();
        assert.ok(await page.getByText("Shell exited.").isVisible(), "what was done stays");
        assert.deepEqual(c.errors, []);
    });
});

test("console web -app shows the app's window in a tab", {skip}, async () => {
    const {url} = await startServer({args: ["web", "-app", "-addr", "127.0.0.1:0"]});
    const c = await open(`${url}&platform=windows`);
    const {page} = c;
    await page.locator("rag-nav").waitFor();
    assert.equal(await page.locator("rag-status").count(), 0);
    await c.press("Control+t");
    await page.locator("rag-tabs .tab").nth(1).waitFor();
    // Another window is another tab, as it is.
    const opened = page.context().waitForEvent("page");
    await page.getByRole("button", {name: "Menu"}).click();
    await page.getByRole("menuitem", {name: "New window"}).click();
    await (await opened).locator("rag-nav").waitFor();
    assert.deepEqual(c.errors, []);
});
