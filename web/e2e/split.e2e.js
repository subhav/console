// The experiment with the window's layout: a sidebar, and two halves.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, openWindow, sessions, until, skip} from "./harness.js";

for (const look of /** @type {const} */ (["windows", "gnome", "mac"])) test(`a sidebar and two halves, on ${look}`, {skip}, async (t) => {
    const {url, env} = await startServer({settings: {experiments: ["layout"]}});
    const w = await openWindow(url, look);
    const {page} = w;
    const sidebar = page.locator("rag-sidebar"), rows = sidebar.locator(".choice:not(.held)");
    /** The names of the tabs in each half. */
    const halves = () => page.locator("rag-tabs").evaluateAll((bars) => bars.map((bar) => [...bar.querySelectorAll(".tab:not(.going, .guest)")].map((t) => t.querySelector(".label")?.textContent)));
    const split = async (/** @type {string[][]} */ expected) => {
        for (let i = 0; i < 100 && JSON.stringify(await halves()) !== JSON.stringify(expected); i++) await page.waitForTimeout(20);
        assert.deepEqual(await halves(), expected);
    };
    const tab = (/** @type {string} */ name) => page.locator("rag-tabs .tab", {hasText: name});
    const main = async () => /** @type {{x: number, y: number, width: number, height: number}} */ (await page.locator("main").boundingBox());
    /** Drags from the middle of something to a place. @param {import("playwright").Locator} from @param {{x: number, y: number}} to */
    const drag = async (from, to, drop = true) => {
        const box = await from.boundingBox();
        assert.ok(box);
        await page.mouse.move(box.x + 40, box.y + box.height / 2);
        await page.mouse.down();
        await page.mouse.move(box.x + 50, box.y + box.height / 2 + 6);
        await page.mouse.move((box.x + to.x) / 2, (box.y + to.y) / 2, {steps: 4});
        await page.mouse.move(to.x, to.y, {steps: 4});
        if (drop) await page.mouse.up();
    };
    const cd = async (/** @type {string} */ dir) => {
        await w.run(`mkdir -p ~/${dir}; cd ~/${dir}`);
    };

    await t.test("the tabs are under the bar, if there are any to choose from", async () => {
        const nav = await page.locator("rag-nav").boundingBox();
        assert.equal(nav?.y, 0);
        assert.equal(await page.locator("rag-tabs").isVisible(), look === "windows"); // where one alone has it too
        await cd("one");
        await page.locator("rag-tabs .new, rag-nav .new").filter({visible: true}).first().click();
        await w.shows(2);
        await w.idle();
        await cd("two");
        assert.equal((await page.locator("rag-tabs").boundingBox())?.y, nav?.height);
        await split([["one - bash", "two - bash"]]);
    });

    await t.test("a tab dropped at a side makes a half of it there", async () => {
        const {x, y, width, height} = await main();
        await drag(tab("two"), {x: x + width * 0.9, y: y + height / 2}, false);
        await page.locator(".dock-here.right").waitFor();
        await page.mouse.up();
        await split([["one - bash"], ["two - bash"]]);
        assert.equal(await page.locator(".dock-here").count(), 0);
        assert.deepEqual(await page.locator(".tab-page").evaluateAll((els) => els.map((el) => el.checkVisibility({contentVisibilityAuto: true}) && el.offsetWidth > 300)), [true, true]);
        await w.addressed("~/two");
    });

    await t.test("the address is that of the half with the focus, where one types", async () => {
        await page.locator(".tab-page:not(.second) .cells").click({position: {x: 200, y: 200}});
        await w.addressed("~/one");
        await page.waitForFunction(() => document.activeElement?.closest(".tab-page:not(.second)"));
        await page.keyboard.type("echo here > ~/typed");
        await page.keyboard.press("Enter");
        await w.idle();
        assert.equal(await page.locator(".tab-page.second .command").count(), 1);
        // A new tab is in it too.
        await page.locator("rag-tabs .new, rag-nav .new").filter({visible: true}).first().click();
        await split([["one - bash", "one - bash"], ["two - bash"]]);
        await w.idle();
        await cd("three");
        await split([["one - bash", "three - bash"], ["two - bash"]]);
    });

    await t.test("they stay so as the page is loaded again", async () => {
        await page.reload();
        await split([["one - bash", "three - bash"], ["two - bash"]]);
        await w.addressed("~/three");
    });

    await t.test("a tab goes from one strip to another, where it's dropped", async () => {
        const two = await tab("two").boundingBox();
        assert.ok(two);
        await drag(tab("three"), {x: two.x + 8, y: two.y + 10});
        await split([["one - bash"], ["three - bash", "two - bash"]]);
        await w.addressed("~/three");
    });

    await t.test("the sidebar has the sessions that aren't here: a tab dropped on it is one", async () => {
        assert.equal(await sidebar.count(), 0);
        await page.getByRole("button", {name: "Sessions"}).first().click();
        await sidebar.waitFor();
        assert.equal(await rows.count(), 0);
        await drag(tab("three"), {x: 100, y: 200}, false);
        await page.locator("rag-sidebar.taking").waitFor();
        await page.mouse.up();
        await split([["one - bash"], ["two - bash"]]);
        await rows.filter({hasText: "three"}).waitFor();
        assert.equal(sessions(env).filter((l) => /detached/.test(l)).length, 1);
        // The last of a half closes that.
        await drag(tab("one"), {x: 100, y: 200});
        await split([["two - bash"]]);
        await page.waitForFunction(() => document.querySelectorAll("rag-sidebar .choice").length === 2);
        assert.ok(!await page.evaluate(() => document.documentElement.classList.contains("split")));
    });

    await t.test("a session comes from it by a click, or to where it's dropped", async () => {
        await rows.filter({hasText: "three"}).click();
        await split([["two - bash", "three - bash"]]);
        const {x, y, width, height} = await main();
        await drag(rows.filter({hasText: "one"}), {x: x + width * 0.1, y: y + height / 2});
        await split([["one - bash"], ["two - bash", "three - bash"]]);
        await w.addressed("~/one");
        assert.equal(await rows.count(), 0);
        await w.idle();
        await w.run("echo still here");
    });

    await t.test("a half's last tab joins the others", async () => {
        const two = await tab("two").boundingBox();
        assert.ok(two);
        await drag(tab("one"), {x: two.x + 8, y: two.y + 10});
        await split([["one - bash", "two - bash", "three - bash"]]);
    });

    await t.test("off, it's all as it was", async () => {
        const {x, y, width, height} = await main();
        await drag(tab("one"), {x: x + width * 0.1, y: y + height / 2});
        await split([["one - bash"], ["two - bash", "three - bash"]]);
        await page.evaluate(async () => (await import(/** @type {any} */ ("/src/settings-file.js"))).changeSettings({experiments: []}));
        await split([["one - bash", "two - bash", "three - bash"]]);
        assert.equal(await sidebar.count(), 0);
        assert.equal(await page.locator(".tab-page:not(.behind)").count(), 1);
        if (look === "windows") assert.equal((await page.locator("rag-tabs").boundingBox())?.y, 0);
    });
});
