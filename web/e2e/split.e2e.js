// The experiment with the window's layout: a sidebar, and two panes.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, openWindow, sessions, until, skip} from "./harness.js";

for (const look of /** @type {const} */ (["windows", "gnome", "mac"])) test(`a sidebar and two panes, on ${look}`, {skip}, async (t) => {
    const {url, env} = await startServer({settings: {experiments: ["layout"]}});
    const w = await openWindow(url, look);
    const {page} = w;
    await page.setViewportSize({width: 1000, height: 600});
    const sidebar = page.locator("rag-sessions.docked"), rows = sidebar.locator(".choice[id]:not(.held, .away)");
    /** The names of the tabs in each pane. */
    const panes = () => page.locator("rag-tabbar").evaluateAll((bars) => bars.map((bar) => [...bar.querySelectorAll(".tab:not(.going, .guest)")].map((t) => t.querySelector(".label")?.textContent)));
    const split = async (/** @type {string[][]} */ expected) => {
        for (let i = 0; i < 100 && JSON.stringify(await panes()) !== JSON.stringify(expected); i++) await page.waitForTimeout(20);
        assert.deepEqual(await panes(), expected);
    };
    const tab = (/** @type {string} */ name) => page.locator("rag-tabbar .tab", {hasText: name});
    const main = async () => /** @type {{x: number, y: number, width: number, height: number}} */ (await page.locator("main").boundingBox());
    /** Drags from the middle of something to a place. @param {import("playwright").Locator} from @param {{x: number, y: number}} to */
    const drag = async (from, to, drop = true) => {
        // Once the tabs and rows are where they're going.
        await page.waitForFunction(() => [...document.querySelectorAll("rag-tabbar, rag-sessions")].every((el) => el.getAnimations({subtree: true}).every((a) => a.timeline !== document.timeline || a.effect?.getComputedTiming().endTime === Infinity)));
        const box = await from.boundingBox();
        assert.ok(box);
        await page.mouse.move(box.x + 40, box.y + box.height / 2);
        await page.mouse.down();
        await page.mouse.move(box.x + 50, box.y + box.height / 2 + 6);
        await page.mouse.move((box.x + to.x) / 2, (box.y + to.y) / 2, {steps: 4});
        await page.mouse.move(to.x, to.y, {steps: 4});
        if (drop) await page.mouse.up();
    };
    const command = "for i in $(seq 500); do echo line $i; done; read; echo more; read";
    const cd = async (/** @type {string} */ dir) => {
        await w.run(`mkdir -p ~/${dir}; cd ~/${dir}`);
    };

    await t.test("the tabs are under the bar, if there are any to choose from", async () => {
        const nav = await page.locator("rag-navbar").boundingBox();
        assert.equal(nav?.y, 0);
        assert.equal(await page.locator("rag-tabbar").isVisible(), look === "windows"); // where one alone has it too
        await cd("one");
        await page.locator("rag-tabbar .new, rag-navbar .new").filter({visible: true}).first().click();
        await w.shows(2);
        await w.idle();
        await cd("two");
        assert.equal((await page.locator("rag-tabbar").boundingBox())?.y, nav?.height);
        await split([["one - bash", "two - bash"]]);
    });

    await t.test("a tab dropped at a side makes a pane of it there", async () => {
        const {x, y, width, height} = await main();
        await drag(tab("two"), {x: x + width * 0.9, y: y + height / 2}, false);
        await page.locator(".dock-here.right").waitFor();
        await page.mouse.up();
        await split([["one - bash"], ["two - bash"]]);
        assert.equal(await page.locator(".dock-here").count(), 0);
        // On Windows a tab in front is one with the console under it.
        if (look === "windows") await page.waitForFunction(() => {
            const colors = ["rag-tabbar .tab.front", "main > .tab-page"].flatMap((s) => [...document.querySelectorAll(s)].map((el) => getComputedStyle(el).backgroundColor));
            return colors.length === 4 && new Set(colors).size === 1;
        });
        assert.deepEqual(await page.locator(".tab-page").evaluateAll((els) => els.map((el) => el.checkVisibility({contentVisibilityAuto: true}) && el.offsetWidth > 300)), [true, true]);
        await w.addressed("~/two");
    });

    await t.test("the address is that of the pane with the focus, where one types", async () => {
        await page.locator(".tab-page:not(.second) .cells").click({position: {x: 200, y: 200}});
        await w.addressed("~/one");
        await page.waitForFunction(() => document.activeElement?.closest(".tab-page:not(.second)"));
        await page.keyboard.type("echo here > ~/typed");
        await page.keyboard.press("Enter");
        await w.idle();
        assert.equal(await page.locator(".tab-page.second .command").count(), 1);
        // A new tab is in it too.
        await page.locator("rag-tabbar .new, rag-navbar .new").filter({visible: true}).first().click();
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
        await page.waitForFunction(() => document.documentElement.classList.contains("with-sidebar"));
        assert.match(await sidebar.locator("h2").innerText(), /^Other sessions( on \S+)?$/);
        const side = await sidebar.boundingBox();
        assert.equal(side?.x, 0);
        assert.equal((await main()).x, side?.width); // pushed over
        // With no room for both it folds; and the button has it slide out over the console.
        await page.setViewportSize({width: 700, height: 600});
        await page.waitForFunction(() => !document.querySelector("rag-sessions.docked"));
        assert.equal((await main()).x, 0);
        await page.getByRole("button", {name: "Sessions"}).first().click();
        const over = page.locator("rag-sessions:popover-open");
        await over.waitFor();
        await page.waitForFunction(() => document.querySelector("rag-sessions")?.getBoundingClientRect().x === 0);
        assert.equal((await main()).x, 0);
        await page.mouse.click(600, 400);
        await over.waitFor({state: "hidden"});
        await page.setViewportSize({width: 1000, height: 600});
        await page.waitForFunction(() => document.documentElement.classList.contains("with-sidebar"));
        assert.equal(await rows.count(), 0);
        await drag(tab("three"), {x: 100, y: 200}, false);
        await page.locator("rag-sessions.taking").waitFor();
        await page.mouse.up();
        await split([["one - bash"], ["two - bash"]]);
        await rows.filter({hasText: "three"}).waitFor();
        assert.equal(sessions(env).filter((l) => /detached/.test(l)).length, 1);
        // The last of a pane closes that.
        await drag(tab("one"), {x: 100, y: 84});
        await split([["two - bash"]]);
        await page.waitForFunction(() => document.querySelectorAll("rag-sessions .choice[id]").length === 2);
        assert.ok(!await page.evaluate(() => document.documentElement.classList.contains("split")));
    });

    await t.test("a session comes from it by a click, or to where it's dropped", async () => {
        const order = (/** @type {string} */ want) => page.waitForFunction((want) => [...document.querySelectorAll("rag-sessions .choice[id] .text")].map((e) => e.textContent).join() === want, want);
        // They're where they were put, and can be put elsewhere.
        await order("one,three");
        await drag(rows.filter({hasText: "one"}), {x: 100, y: 330});
        await order("three,one");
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

    await t.test("a pane's last tab joins the others", async () => {
        const two = await tab("two").boundingBox();
        assert.ok(two);
        await drag(tab("one"), {x: two.x + 8, y: two.y + 10});
        await split([["one - bash", "two - bash", "three - bash"]]);
    });

    await t.test("what's dragged is a row over the sidebar, and a tab elsewhere; and goes to its place", async () => {
        const piece = page.locator("rag-sessions .piece"), empty = page.locator("rag-sessions .choice.held");
        await drag(tab("three"), {x: 100, y: 200}, false);
        await page.waitForFunction(() => {
            const [piece, place] = [".piece:not(.tab)", ".choice.held:not(.piece)"].map((s) => document.querySelector(`rag-sessions ${s}`));
            return piece instanceof HTMLElement && place instanceof HTMLElement && piece.offsetWidth === place.offsetWidth && piece.offsetHeight === place.offsetHeight;
        });
        await page.mouse.up();
        await piece.waitFor({state: "detached"});
        await rows.filter({hasText: "three"}).waitFor();
        // Let go where nothing would take it, it's back.
        await drag(rows.filter({hasText: "three"}), {x: 600, y: 300}, false);
        await page.locator("rag-sessions .piece.tab").waitFor();
        assert.equal(await empty.count(), 0);
        await page.mouse.move(500, 20, {steps: 3});
        await page.locator("rag-sessions .piece.nowhere").waitFor();
        await page.mouse.up();
        await piece.waitFor({state: "detached"});
        assert.equal(await rows.filter({hasText: "three"}).count(), 1);
        // In the strip it's one of the tabs there, and no pane is made for it.
        const two = await tab("two").boundingBox();
        assert.ok(two);
        await drag(rows.filter({hasText: "three"}), {x: two.x + two.width - 4, y: two.y + 10}, false);
        await page.locator("rag-tabbar .tab.guest").waitFor();
        await page.mouse.up();
        await split([["one - bash", "two - bash", "three - bash"]]);
        await w.idle();
        await tab("one").click();
        await w.addressed("~/one");
    });

    await t.test("a command's output has a tab beside it, which goes on with it", async () => {
        await w.start(command);
        await page.locator(".tab-page:not(.behind, .aside) .output").getByText("line 500", {exact: true}).waitFor();
        await page.locator(".tab-page:not(.behind, .aside) rag-console .command", {hasText: "seq 500"}).locator(".cell.input").click({button: "right"});
        await page.getByRole("menuitem", {name: "Open output in tab"}).click();
        await split([[command, "two - bash", "three - bash"], [command]]);
        const output = page.locator(".second rag-output");
        await output.getByText("line 500", {exact: true}).waitFor();
        // The console has the focus still, so what's typed goes to it.
        await page.keyboard.press("Enter");
        await output.getByText("more", {exact: true}).waitFor();
        // Scrolled up, lines that weren't sent are loaded, and it stays there.
        await output.locator(".cells").evaluate((el) => (el.scrollTop = 0));
        await output.getByText("line 1", {exact: true}).waitFor();
        await page.keyboard.press("Enter");
        await w.idle();
        assert.equal(await output.locator(".cells").evaluate((el) => el.scrollTop), 0);
        assert.equal(await output.locator(".line").count() < 500, true);
    });

    await t.test("and so have the variables, and a file; they go with it", async () => {
        await page.keyboard.press(look === "mac" ? "Meta+Shift+p" : "Control+Shift+p");
        await page.keyboard.type("Show variables");
        await page.keyboard.press("Enter");
        await page.locator(".second:not(.behind) rag-variables input").waitFor();
        await page.waitForFunction(() => document.activeElement?.closest("rag-variables"));
        await w.addressed("~/one");
        assert.deepEqual((await panes())[1][1], "Variables");
        await tab("Variables").click({button: "middle"}); // which goes back to the console
        await page.waitForFunction(() => !document.querySelector("rag-variables"));
        await w.run("echo some text > ~/one/note.txt; echo ./note.txt:1");
        await page.locator(".tab-page:not(.behind, .aside) a.link.file", {hasText: "note.txt"}).last().click();
        await page.locator(".second:not(.behind) rag-file").getByText("some text").waitFor();
        await split([["one - bash", "two - bash", "three - bash"], [command, "note.txt"]]);
        // Not kept over a reload; the console is.
        await page.reload();
        await split([["one - bash", "two - bash", "three - bash"]]);
        await w.idle();
    });

    await t.test("over a reload, each has a tab shown, though what was isn't kept", async () => {
        await page.waitForFunction(() => document.documentElement.classList.contains("with-sidebar"));
        const {x, y, width, height} = await main();
        await drag(tab("three"), {x: x + width * 0.9, y: y + height / 2});
        await split([["one - bash", "two - bash"], ["three - bash"]]);
        await tab("one").click();
        await page.locator(".tab-page:not(.behind, .aside) a.link.file", {hasText: "note.txt"}).last().click();
        await split([["one - bash", "two - bash"], ["three - bash", "note.txt"]]);
        await page.reload();
        await split([["one - bash", "two - bash"], ["three - bash"]]);
        await page.locator(".tab-page.second:not(.behind)").waitFor();
        assert.equal(await page.locator(".tab-page:not(.behind)").count(), 2);
        await page.waitForFunction(() => document.documentElement.classList.contains("with-sidebar"));
        const two = await tab("two").boundingBox();
        assert.ok(two);
        await drag(tab("three"), {x: two.x + two.width - 4, y: two.y + 10});
        await split([["one - bash", "two - bash", "three - bash"]]);
        await w.idle();
    });

    await t.test("off, it's all as it was", async () => {
        const {x, y, width, height} = await main();
        await drag(tab("one"), {x: x + width * 0.1, y: y + height / 2});
        await split([["one - bash"], ["two - bash", "three - bash"]]);
        await page.evaluate(async () => (await import(/** @type {any} */ ("/src/app/settings-file.js"))).changeSettings({experiments: []}));
        await split([["one - bash", "two - bash", "three - bash"]]);
        assert.equal(await sidebar.count(), 0);
        assert.equal((await main()).x, 0);
        assert.equal(await page.locator(".tab-page:not(.behind)").count(), 1);
        if (look === "windows") assert.equal((await page.locator("rag-tabbar").boundingBox())?.y, 0);
    });
});
