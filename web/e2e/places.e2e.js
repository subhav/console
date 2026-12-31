// The status bar's button: other windows, sessions and hosts.
import {test} from "node:test";
import assert from "node:assert/strict";
import {mkdirSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {startServer, open, sessions, skip} from "./harness.js";

test("sessions and hosts", {skip}, async (t) => {
    const {url, home} = await startServer();
    mkdirSync(join(home, ".ssh"));
    writeFileSync(join(home, ".ssh", "config"), "Host devbox buildbox\nHost *.internal\n");
    const c = await open(url);
    const button = c.page.locator("rag-status button");
    const rows = (page = c.page) => page.locator("rag-picker .choice").evaluateAll((els) => els.map((el) => [...el.children].filter((s) => s.className !== "action").map((s) => s.textContent).filter(Boolean).join(" | ")));
    const chosen = () => c.page.locator("rag-picker [aria-selected=true]").innerText();
    const isOpen = () => c.page.locator("rag-picker").evaluate((el) => el.open);
    const listed = (page, text) => page.locator("rag-picker .choice", {hasText: text}).waitFor({state: "attached"});

    // A session left running, its window lost without a goodbye.
    const other = await open(url);
    await other.run("mkdir left && cd left");
    await other.start("sleep 100");

    await t.test("lists them, and narrows to what's typed", async () => {
        await button.click();
        await listed(c.page, "sleep 100");
        await listed(c.page, "devbox");
        // And the shells there are, whichever this computer has.
        const all = await rows();
        const shells = all.filter((r) => r.startsWith("New Tab with "));
        assert.deepEqual(all.filter((r) => !shells.includes(r)), ["New Window | Ctrl+N", "Detach Session | Close it here, and leave the session running", "Find… | Ctrl+F", "Show Variables", "Settings | Ctrl+,", "Keyboard Shortcuts | Ctrl+Shift+?", "About Raggedy Console", "sleep 100 | ~/project/left", "devbox | SSH", "buildbox | SSH"]);
        assert.match(await chosen(), /^New Window/);
        for (let i = 0; i < 7 + shells.length; i++) await c.press("ArrowDown");
        assert.match(await chosen(), /sleep 100/);
        await c.type("dev");
        assert.deepEqual(await rows(), ["devbox | SSH", "dev | SSH"]);
        assert.match(await chosen(), /^devbox/);
        await c.press("Escape");
        assert.equal(await isOpen(), false);
        await c.type("x"); // at the prompt again
        assert.equal(await c.doc(), "x");
        await c.press("Backspace");
    });

    await t.test("opens a window on another host, from one that's been used", async () => {
        await c.run("true");
        await button.click();
        await c.type("me@elsewhere");
        const opened = c.page.context().waitForEvent("page");
        await c.press("Enter");
        const page = await opened;
        await page.waitForFunction(() => {
            const [place] = JSON.parse(sessionStorage.getItem("places") ?? "[{}]");
            return place.host === "me@elsewhere" && place.to === "me@elsewhere";
        });
        await page.close();
    });

    await t.test("says how many have no window, and goes to one in another", async () => {
        await other.detach();
        // One whose window closed ends soon, so isn't listed.
        const closed = await open(url);
        await closed.run("mkdir closed && cd closed");
        await closed.page.close();
        const fresh = await open(url);
        await fresh.page.waitForFunction(() => document.querySelector("rag-status button").innerText === "1 detached");
        await fresh.page.locator("rag-status button").click();
        const opened = fresh.page.context().waitForEvent("page");
        await fresh.page.locator("rag-picker .choice", {hasText: "sleep 100"}).click();
        const page = await opened;
        await page.waitForFunction(() => document.querySelector("rag-console")?.session.running?.input === "sleep 100");
        assert.equal(await page.locator("rag-status [role=status]").innerText(), "~/project/left");
        assert.ok(await fresh.eval((el) => el.session.connected), "the one it's asked in stays, though it's not been used");
        // Where it was left, a new shell is another tab's too.
        const another = other.page.context().waitForEvent("page");
        await other.page.getByRole("button", {name: "New shell"}).click();
        await (await another).waitForSelector(".current .cm-content");
        assert.equal(await other.page.getByRole("button", {name: "New shell"}).count(), 1);
    });

    await t.test("in the app's windows, the accent is the user's, as readable text", async () => {
        const accent = (page) => page.evaluate(() => {
            const el = document.body.appendChild(document.createElement("i"));
            el.style.color = "oklch(from var(--accent) l c h)";
            const [l, , h] = (getComputedStyle(el).color.match(/[\d.]+/g) ?? []).map(Number);
            el.remove();
            return {l, h};
        });
        const pale = `${url}&accent=%23ffb900`;
        const [ours, light, dark] = [await open(url), await open(pale), await open(pale, {colorScheme: "dark"})];
        const [a, b, d] = [await accent(ours.page), await accent(light.page), await accent(dark.page)];
        assert.ok(a.h > 200 && a.h < 280, `the console's own is blue: ${a.h}`);
        assert.ok(b.h > 60 && b.h < 100 && b.l < 0.55, `yellow, darkened: ${b.h} ${b.l}`);
        assert.ok(d.h > 60 && d.h < 100 && d.l > 0.7, `yellow, light: ${d.h} ${d.l}`);
        // Windows has its own shades for that, which are taken as they are.
        const shades = `${url}&accent=${encodeURIComponent("rgb(37,130,146) rgb(29,105,120) rgb(113,212,219)")}`;
        for (const [colorScheme, shade] of /** @type {const} */ ([["light", "rgb(29, 105, 120)"], ["dark", "rgb(113, 212, 219)"]])) {
            const {page} = await open(shades, {colorScheme});
            assert.equal(await page.evaluate(() => {
                document.body.style.color = "var(--accent)";
                return getComputedStyle(document.body).color;
            }), shade);
        }
    });
});
