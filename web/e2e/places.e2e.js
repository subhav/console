// The status bar's button: other windows, sessions and hosts.
import {test} from "node:test";
import assert from "node:assert/strict";
import {mkdirSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {startServer, open, sessions, skip} from "./harness.js";

test("sessions and hosts", {skip}, async (t) => {
    const {url, home, env} = await startServer();
    mkdirSync(join(home, ".ssh"));
    writeFileSync(join(home, ".ssh", "config"), "Host devbox buildbox\nHost *.internal\n");
    const c = await open(url);
    const button = c.page.locator("rag-status button");
    const rows = (page = c.page) => page.locator("rag-picker .choice").evaluateAll((els) => els.map((el) => [...el.children].map((s) => s.textContent).filter(Boolean).join(" | ")));
    const chosen = () => c.page.locator("rag-picker [aria-selected=true]").innerText();
    const isOpen = () => c.page.locator("rag-picker").evaluate((el) => el.open);
    const listed = (page, text) => page.locator("rag-picker .choice", {hasText: text}).waitFor({state: "attached"});

    // A session left running, its window lost without a goodbye.
    const other = await open(url);
    await other.run("mkdir left && cd left");
    await other.run("sleep 100", {wait: false});

    await t.test("lists them, and narrows to what's typed", async () => {
        await button.click();
        await listed(c.page, "sleep 100");
        await listed(c.page, "devbox");
        assert.deepEqual(await rows(), ["New window | Ctrl-N", "Detach | Close the window, and leave its session running", "~/project/left | sleep 100 · open in another window", "devbox", "buildbox"]);
        assert.match(await chosen(), /^New window/);
        await c.press("ArrowDown");
        await c.press("ArrowDown");
        assert.match(await chosen(), /sleep 100/);
        await c.page.keyboard.type("dev");
        assert.deepEqual(await rows(), ["devbox", "dev"]);
        assert.equal(await chosen(), "devbox");
        await c.press("Escape");
        assert.equal(await isOpen(), false);
        await c.page.keyboard.type("x"); // at the prompt again
        assert.equal(await c.doc(), "x");
        await c.press("Backspace");
    });

    await t.test("opens a window on another host", async () => {
        await button.click();
        await c.page.keyboard.type("me@elsewhere");
        const opened = c.page.context().waitForEvent("page");
        await c.press("Enter");
        const page = await opened;
        await page.waitForFunction(() => sessionStorage.getItem("host") === "me@elsewhere" && sessionStorage.getItem("to") === "me@elsewhere");
        await page.close();
    });

    await t.test("says how many have no window, and goes to one from a window not used", async () => {
        await other.press("Control+Shift+P");
        await other.page.locator("rag-picker .choice", {hasText: "Detach"}).click();
        await other.page.getByText("Detached: the session is still running.").waitFor();
        await other.page.close();
        // One whose window closed ends soon, so isn't listed.
        const closed = await open(url);
        await closed.run("mkdir closed && cd closed");
        await closed.page.close();
        const fresh = await open(url);
        const left = await fresh.eval((el) => el.session.id);
        await fresh.page.waitForFunction(() => document.querySelector("rag-status button").innerText === "1 detached");
        await fresh.page.locator("rag-status button").click();
        await fresh.page.locator("rag-picker .choice", {hasText: "sleep 100"}).click();
        await fresh.page.waitForFunction(() => document.querySelector("rag-console")?.session.running?.input === "sleep 100");
        assert.equal(await fresh.page.locator("rag-status [role=status]").innerText(), "~/project/left");
        assert.match(sessions(env).find((l) => l.startsWith(left)), /closing/, "the one it left");
        assert.deepEqual(fresh.errors, []);
    });

    await t.test("in another window, from one that's been used", async () => {
        await c.run("echo used");
        await button.click();
        await listed(c.page, "sleep 100");
        const opened = c.page.context().waitForEvent("page");
        await c.page.locator("rag-picker .choice", {hasText: "sleep 100"}).click();
        const page = await opened;
        await page.waitForFunction(() => document.querySelector("rag-console")?.session.running?.input === "sleep 100");
        assert.equal(await c.lastOutput(), "used");
        assert.deepEqual(c.errors, []);
    });

    await t.test("works from a page of another origin", async () => {
        const c = await open(url, {origin: "http://wails.localhost"});
        await c.page.locator("rag-status button").click();
        await listed(c.page, "sleep 100");
        await listed(c.page, "devbox");
        assert.deepEqual(c.errors, []);
    });
});
