// The app's window as each platform's look: Windows, GNOME, GTK 3, a Mac.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startApp, open, openWindow, skip} from "./harness.js";

test("a window looks as its platform's do", {skip}, async (t) => {
    const {url} = await startApp();
    /** Where things are, from the top. @param {Awaited<ReturnType<typeof openWindow>>} w @param {string[]} names */
    const tops = (w, ...names) => w.page.evaluate((names) => names.map((n) => document.querySelector(n)?.getBoundingClientRect().top), names);

    await t.test("Windows: the tabs are the title bar", async () => {
        const w = await openWindow(url);
        assert.deepEqual(await tops(w, "rag-tabs", "rag-nav"), [0, 40]);
        const height = (/** @type {string} */ b) => w.page.locator(`.window-buttons:visible .${b}`).evaluate((e) => e.getBoundingClientRect().height);
        assert.deepEqual([await height("minimize"), await height("maximize"), await height("close")], [40, 40, 40]);
        await w.page.getByRole("button", {name: "Menu"}).click();
        assert.match(await w.page.getByRole("menuitem").first().innerText(), /^New tab\s+Ctrl\+T$/);
        assert.deepEqual(w.errors, []);
    });

    await t.test("Windows: the only tab moves the window, and has its own menu", async () => {
        const w = await openWindow(url);
        const {page} = w;
        await page.mouse.move(60, 25);
        await page.mouse.down();
        await page.mouse.move(80, 25, {steps: 4});
        await page.mouse.up();
        assert.deepEqual(await w.asked("drag"), ["drag"]);
        // What's empty beside it does too, and has the window's menu.
        await page.mouse.click(450, 18, {button: "right"});
        await page.mouse.click(450, 18, {button: "middle"});
        await page.mouse.dblclick(450, 18);
        assert.deepEqual(await w.asked("title-click"), ["title-click:right", "title-click:middle", "title-click:double"]);
        const drag = async (/** @type {number} */ x, /** @type {number} */ y) => {
            await page.mouse.move(x, y);
            await page.mouse.down();
            await page.mouse.move(x + 20, y, {steps: 4});
            await page.mouse.up();
            return (await w.asked("drag")).length;
        };
        assert.equal(await drag(450, 18), 2);
        // The bar under it doesn't; nor its buttons.
        assert.equal(await drag(300, 60), 2);
        const button = /** @type {{x: number, y: number}} */ (await page.getByRole("button", {name: "Minimize"}).boundingBox());
        assert.equal(await drag(button.x + 5, button.y + 10), 2);
        await w.tabs.click({button: "right", position: {x: 30, y: 10}});
        await page.getByRole("menuitem", {name: "Close tab"}).waitFor();
        assert.equal((await w.asked("title-click")).length, 3);
        await page.keyboard.press("Escape");
        // One of two is dragged by itself.
        await page.getByRole("button", {name: "New tab"}).click();
        await w.tabs.nth(1).waitFor();
        assert.equal(await drag(60, 25), 2);
        assert.deepEqual(w.errors, []);
    });

    await t.test("GNOME: the bar is, with the tabs under it once there are two", async () => {
        const w = await openWindow(url, "gnome");
        const {page} = w;
        assert.equal(await page.locator("rag-tabs").isVisible(), false);
        await page.getByRole("button", {name: "New tab"}).click();
        await page.locator("rag-tabs .tab").nth(1).waitFor();
        assert.deepEqual(await tops(w, "rag-nav", "rag-tabs"), [0, 46]);
        // The user's own arrangement of its buttons.
        await page.evaluate(() => dispatchEvent(new CustomEvent("frame", {detail: {buttons: "close:"}})));
        await page.locator("rag-nav .window-buttons.left .close").waitFor();
        assert.equal(await page.locator(".window-buttons button:visible").count(), 1);
        // And the font, the cursor and the contrast.
        const look = () => page.evaluate(() => {
            const {classList, style} = document.documentElement;
            return [style.getPropertyValue("--mono"), classList.contains("steady"), classList.contains("contrast"), classList.contains("close-left")];
        });
        await page.evaluate(() => dispatchEvent(new CustomEvent("frame", {detail: {buttons: "close:", mono: "Ubuntu Mono", steady: true, contrast: true}})));
        assert.deepEqual(await look(), ['"Ubuntu Mono", monospace'.replace(" ", "\\ "), true, true, true]);
        await page.getByRole("button", {name: "Menu"}).click();
        assert.match(await page.getByRole("menuitem").first().innerText(), /^New Tab\s+Ctrl\+T$/);
        await page.keyboard.press("Escape");
        assert.deepEqual(w.errors, []);
    });

    await t.test("a browser's window, where only the app says there's to be more contrast", async () => {
        const w = await open(url, {platform: "gnome"});
        const contrast = () => w.page.evaluate(() => document.documentElement.matches(".app-window.contrast"));
        for (const says of ["", "1"]) {
            await w.page.evaluate((says) => Object.assign(sessionStorage, {app: "window", contrast: says}), says);
            await w.page.reload();
            await w.page.locator(".app-window .tab-page:not(.behind) .current .cm-content").waitFor();
            assert.equal(await contrast(), says === "1");
        }
        assert.deepEqual(w.errors, []);
    });

    await t.test("a Linux desktop from before libadwaita: GTK 3's look", async () => {
        const w = await openWindow(url, "gnome");
        const {page} = w;
        const bar = () => page.locator("rag-nav").evaluate((el) => getComputedStyle(el).borderImageSource);
        assert.equal(await bar(), "none");
        await page.evaluate(() => sessionStorage.setItem("gtk", "3")); // as the app says: see launch in src/app.js
        await page.reload();
        await page.locator(".tab-page:not(.behind) .current .cm-content").waitFor();
        await page.waitForFunction(() => document.documentElement.matches(".gtk3"));
        const ground = (/** @type {string} */ color) => page.waitForFunction((color) => getComputedStyle(document.body).backgroundColor === color, color);
        await ground("rgb(255, 255, 255)");
        await page.waitForTimeout(400); // it fades
        assert.match(await bar(), /^url\("data:image\/png/);
        // Its corners are of its own pixels, of which there are more for a denser screen.
        const slice = () => page.locator("rag-nav").evaluate((el) => getComputedStyle(el).borderImageSlice);
        assert.equal(await slice(), "12 fill");
        const cdp = await page.context().newCDPSession(page);
        const {width, height} = /** @type {{width: number, height: number}} */ (page.viewportSize());
        const at100 = await bar();
        await cdp.send("Emulation.setDeviceMetricsOverride", {width, height, deviceScaleFactor: 2, mobile: false});
        await page.evaluate(() => dispatchEvent(new Event("resize"))); // or a media query's, neither of which this sends
        await page.waitForFunction(() => getComputedStyle(/** @type {Element} */ (document.querySelector("rag-nav"))).borderImageSlice === "24 fill");
        await page.waitForTimeout(400);
        assert.notEqual(await bar(), at100);
        await cdp.send("Emulation.clearDeviceMetricsOverride");
        await page.evaluate(() => dispatchEvent(new Event("resize")));
        // Each state fades as the theme says; and nothing does, if the user wants no animations.
        const fade = () => page.locator("rag-nav .search").evaluate((el) => getComputedStyle(el).transitionDuration.split(", ")[0]);
        const seconds = async () => Number.parseFloat(await fade());
        assert.equal(await seconds(), 0.3);
        await page.locator("rag-nav .search").hover();
        await page.mouse.down();
        assert.equal(await seconds(), 0.05);
        await page.mouse.move(400, 300);
        await page.mouse.up();
        await page.emulateMedia({reducedMotion: "reduce"});
        assert.deepEqual(await page.evaluate(() => ["rag-nav", ".address", ".tab", ".tab .close"].map((s) => getComputedStyle(/** @type {Element} */ (document.querySelector(s))).transitionProperty)), Array(4).fill("none"));
        await page.emulateMedia({reducedMotion: null});
        // The user changes their theme: the app has drawn it again.
        await page.route("**/gtk3-theme.css?2", (route) => route.fulfill({contentType: "text/css", body: ".gnome.gtk3 { --theme-base: #102030; --bar-height: 60px; }"}));
        for (const theme of [1, 2]) await page.evaluate((theme) => dispatchEvent(new CustomEvent("frame", {detail: {theme}})), theme);
        await ground("rgb(16, 32, 48)");
        assert.equal(await page.locator("rag-nav").evaluate((el) => el.getBoundingClientRect().height), 60);
        assert.deepEqual(w.errors, []);
    });

    await t.test("a Mac: room for the system's buttons, and what its menu bar asks for", async () => {
        const w = await openWindow(url, "mac");
        const {page} = w;
        assert.equal(await page.locator(".window-buttons:visible").count(), 0);
        assert.ok(((await page.getByRole("button", {name: "Sessions"}).boundingBox())?.x ?? 0) >= 80);
        await page.evaluate(() => dispatchEvent(new CustomEvent("action", {detail: "newTab"})));
        await page.locator("rag-tabs .tab").nth(1).waitFor();
        await page.getByRole("button", {name: "Menu"}).click();
        assert.match(await page.getByRole("menuitem").first().innerText(), /^New Tab\s+⌘T$/);
        assert.deepEqual(w.errors, []);
    });

    await t.test("in WebKit, which can't say what moves the window, the page does", async () => {
        const w = await openWindow(url, "gnome", true);
        const {page} = w;
        // Dragged, even by a button, it moves the window, and does nothing else.
        const home = /** @type {{x: number, y: number}} */ (await page.getByRole("button", {name: "New tab"}).boundingBox());
        await page.mouse.move(home.x + 10, home.y + 10);
        await page.mouse.down();
        await page.mouse.move(home.x + 30, home.y + 10, {steps: 3});
        await page.mouse.up();
        assert.deepEqual(await w.asked("wails:drag"), ["wails:drag"]);
        assert.equal(await w.tabs.count(), 1);
        assert.deepEqual(w.errors, []);
    });

    await t.test("a window the app says is in use looks so, though its page is without the keyboard", async () => {
        const w = await openWindow(url, "gnome", true);
        const {page} = w;
        const unfocused = () => page.evaluate(() => document.documentElement.classList.contains("unfocused"));
        const frame = (/** @type {object} */ detail) => page.evaluate((detail) => dispatchEvent(new CustomEvent("frame", {detail})), detail);
        await page.evaluate(() => {
            document.hasFocus = () => false;
            dispatchEvent(new Event("blur"));
        });
        assert.equal(await unfocused(), true);
        await frame({active: true});
        await page.evaluate(() => dispatchEvent(new Event("blur")));
        assert.equal(await unfocused(), false);
        await frame({active: false});
        assert.equal(await unfocused(), true);
        assert.deepEqual(w.errors, []);
    });

    await t.test("in WebKit, the menus are the system's", async () => {
        const w = await openWindow(url, "gnome", true);
        const {page} = w;
        const last = async () => JSON.parse((await w.asked("menu:")).at(-1)?.slice(5) ?? "null");
        const tell = (/** @type {number | null} */ detail) => page.evaluate((detail) => dispatchEvent(new CustomEvent("menu", {detail})), detail);
        const button = page.getByRole("button", {name: "Menu"});
        await button.click();
        const menu = await last();
        assert.deepEqual(menu.items.slice(0, 7), [
            {text: "New Tab", key: "Ctrl+T", disabled: false}, {text: "New Window", key: "Ctrl+N", disabled: false}, null,
            {text: "Previous Folder", key: "Alt+Left", disabled: true}, {text: "Next Folder", key: "Alt+Right", disabled: true}, null,
            {text: "Command Palette…", key: "Ctrl+Shift+P", disabled: false},
        ]);
        const {x, y, width, height} = menu;
        assert.deepEqual({x, y, width, height}, await button.boundingBox());
        assert.equal(await page.getByRole("menu").count(), 0, "and not the page's");
        assert.equal(await button.getAttribute("aria-expanded"), "true", "pressed while it's open");
        await tell(0);
        await tell(null);
        assert.equal(await button.getAttribute("aria-expanded"), "false");
        await w.tabs.nth(1).waitFor();
        // Where the user right-clicks, of the tab there.
        await w.idle();
        await w.tabs.first().click({button: "right", position: {x: 30, y: 10}});
        const tab = await last();
        assert.deepEqual([tab.width, tab.height], [0, 0]);
        await tell(tab.items.findIndex((/** @type {{text: string} | null} */ i) => i?.text === "Close Tab"));
        await w.tabs.nth(1).waitFor({state: "detached"});
        assert.deepEqual(w.errors, []);
    });
});
