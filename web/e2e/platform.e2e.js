// The app's window as each platform's look: Windows, GNOME, GTK 3, a Mac.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startApp, open, openWindow, skip} from "./harness.js";

/** Has a page be as if the app had launched it so, once it reloads. @param {import("playwright").Page} page @param {Partial<import("../src/app/app-protocol").Launch>} as */
const launchedAs = (page, as) => page.evaluate((as) => sessionStorage.setItem("launch", JSON.stringify({...JSON.parse(sessionStorage.launch), ...as})), as);

test("a window looks as its platform's do", {skip}, async (t) => {
    const {url} = await startApp();
    /** Where things are, from the top. */
    const tops = (w, ...names) => w.page.evaluate((names) => names.map((n) => document.querySelector(n)?.getBoundingClientRect().top), names);

    await t.test("Windows: the tabs are the title bar", async () => {
        const w = await openWindow(url);
        assert.deepEqual(await tops(w, "rag-tabbar", "rag-navbar"), [0, 40]);
        const height = (b) => w.page.locator(`.window-buttons:visible .${b}`).evaluate((e) => e.getBoundingClientRect().height);
        assert.deepEqual([await height("minimize"), await height("maximize"), await height("close")], [40, 40, 40]);
        await w.page.getByRole("button", {name: "Menu"}).click();
        assert.match(await w.page.getByRole("menuitem").first().innerText(), /^New tab\s+Ctrl\+T$/);
    });

    await t.test("Windows: the only tab moves the window, and has its own menu", async () => {
        const w = await openWindow(url);
        const {page} = w;
        await w.drag([60, 25], [80, 25]);
        assert.deepEqual(await w.asked("drag"), ["drag"]);
        // What's empty beside it does too, and has the window's menu.
        await page.mouse.click(450, 18, {button: "right"});
        await page.mouse.click(450, 18, {button: "middle"});
        await page.mouse.dblclick(450, 18);
        assert.deepEqual(await w.asked("title-click"), ["title-click:right", "title-click:middle", "title-click:double"]);
        const drag = async (x, y) => {
            await w.drag([x, y], [x + 20, y]);
            return (await w.asked("drag")).length;
        };
        assert.equal(await drag(450, 18), 2);
        // The bar under it doesn't; nor its buttons.
        assert.equal(await drag(300, 60), 2);
        const button = await page.getByRole("button", {name: "Minimize"}).boundingBox();
        assert.equal(await drag(button.x + 5, button.y + 10), 2);
        await w.tabs.click({button: "right", position: {x: 30, y: 10}});
        await page.getByRole("menuitem", {name: "Close tab"}).waitFor();
        assert.equal((await w.asked("title-click")).length, 3);
        await page.keyboard.press("Escape");
        // One of two is dragged by itself.
        await page.getByRole("button", {name: "New tab"}).click();
        await w.tabs.nth(1).waitFor();
        assert.equal(await drag(60, 25), 2);
    });

    await t.test("Windows: a menu unrolls from where it opens, unless the user wants no animations", async () => {
        const {page} = await openWindow(url);
        const at = (y) => page.evaluate(async (y) => {
            const menu = [...document.querySelectorAll("rag-menu")].find((m) => !m.matches(".under") && m.items().length);
            await menu.showAt(100, y);
            return getComputedStyle(menu).animationName;
        }, y);
        const {height} = page.viewportSize();
        assert.deepEqual([await at(100), await at(height - 20), await at(100)], ["unroll", "unroll-up", "unroll"]);
        await page.emulateMedia({reducedMotion: "reduce"});
        assert.equal(await at(100), "none");
    });

    await t.test("a Mac's own menu is for selected text, and ours for the rest", async () => {
        const w = await openWindow(url, "mac");
        await w.run("echo hi");
        const line = w.last.locator(".line", {hasText: "hi"});
        const browsers = () => line.evaluate((el) => el.dispatchEvent(new MouseEvent("contextmenu", {bubbles: true, cancelable: true})));
        assert.equal(await browsers(), false);
        await w.page.keyboard.press("Escape");
        await line.evaluate((el) => getSelection()?.selectAllChildren(el));
        assert.equal(await browsers(), true);
    });

    await t.test("GNOME: the bar is, with the tabs under it once there are two", async () => {
        const w = await openWindow(url, "gnome");
        const {page} = w;
        assert.equal(await page.locator("rag-tabbar").isVisible(), false);
        await page.getByRole("button", {name: "New tab"}).click();
        await page.locator("rag-tabbar .tab").nth(1).waitFor();
        await page.waitForFunction(() => !document.querySelector("rag-tabbar").getAnimations().length);
        assert.deepEqual(await tops(w, "rag-navbar", "rag-tabbar"), [0, 46]);
        // The user's own arrangement of its buttons.
        await w.tell("frame", {buttons: "close:"});
        await page.locator("rag-navbar .window-buttons.left .close").waitFor();
        assert.equal(await page.locator(".window-buttons button:visible").count(), 1);
        // And the font, the cursor and the contrast.
        const look = () => page.evaluate(() => {
            const root = document.documentElement;
            const {classList} = root;
            return [getComputedStyle(root).getPropertyValue("--mono"), classList.contains("steady"), classList.contains("contrast"), classList.contains("close-left")];
        });
        await w.tell("frame", {buttons: "close:", mono: "Ubuntu Mono", steady: true, contrast: true});
        assert.deepEqual(await look(), ['"Ubuntu Mono", monospace'.replace(" ", "\\ "), true, true, true]);
        await page.getByRole("button", {name: "Menu"}).click();
        assert.match(await page.getByRole("menuitem").first().innerText(), /^New Tab\s+Ctrl\+T$/);
        await page.keyboard.press("Escape");
    });

    await t.test("a browser's window, where only the app says there's to be more contrast", async () => {
        const w = await open(url, {platform: "gnome"});
        const contrast = () => w.page.evaluate(() => document.documentElement.matches(".app-window.contrast"));
        for (const says of [false, true]) {
            await launchedAs(w.page, {app: "window", contrast: says});
            await w.page.reload();
            await w.page.locator(".app-window .tab-page:not(.behind) .current .cm-content").waitFor();
            assert.equal(await contrast(), says);
        }
    });

    await t.test("a Linux desktop from before libadwaita: GTK 3's look", async () => {
        const w = await openWindow(url, "gnome");
        const {page} = w;
        const bar = () => page.locator("rag-navbar").evaluate((el) => getComputedStyle(el).borderImageSource);
        assert.equal(await bar(), "none");
        await launchedAs(page, {gtk3: true});
        await page.reload();
        await page.locator(".tab-page:not(.behind) .current .cm-content").waitFor();
        await page.waitForFunction(() => document.documentElement.matches(".gtk3"));
        const ground = (color) => page.waitForFunction((color) => getComputedStyle(document.body).backgroundColor === color, color);
        await ground("rgb(255, 255, 255)");
        await page.waitForTimeout(400); // it fades
        assert.match(await bar(), /^url\("data:image\/png/);
        // Its corners are of its own pixels, of which there are more for a denser screen.
        const slice = () => page.locator("rag-navbar").evaluate((el) => getComputedStyle(el).borderImageSlice);
        assert.equal(await slice(), "12 fill");
        const cdp = await page.context().newCDPSession(page);
        const {width, height} = page.viewportSize();
        const at100 = await bar();
        await cdp.send("Emulation.setDeviceMetricsOverride", {width, height, deviceScaleFactor: 2, mobile: false});
        await page.evaluate(() => dispatchEvent(new Event("resize"))); // or a media query's, neither of which this sends
        await page.waitForFunction(() => getComputedStyle(document.querySelector("rag-navbar")).borderImageSlice === "24 fill");
        await page.waitForTimeout(400);
        assert.notEqual(await bar(), at100);
        await cdp.send("Emulation.clearDeviceMetricsOverride");
        await page.evaluate(() => dispatchEvent(new Event("resize")));
        // Each state fades as the theme says; and nothing does, if the user wants no animations.
        const fade = () => page.locator("rag-navbar .search").evaluate((el) => getComputedStyle(el).transitionDuration.split(", ")[0]);
        const seconds = async () => Number.parseFloat(await fade());
        assert.equal(await seconds(), 0.3);
        await page.locator("rag-navbar .search").hover();
        await page.mouse.down();
        assert.equal(await seconds(), 0.05);
        await page.mouse.move(400, 300);
        await page.mouse.up();
        await page.emulateMedia({reducedMotion: "reduce"});
        assert.deepEqual(await page.evaluate(() => ["rag-navbar", ".address", ".tab", ".tab .close"].map((s) => getComputedStyle(document.querySelector(s)).transitionProperty)), Array(4).fill("none"));
        await page.emulateMedia({reducedMotion: null});
        // The user changes their theme: the app has drawn it again.
        await page.route("**/gtk3-theme.css?2", (route) => route.fulfill({contentType: "text/css", body: ".gnome.gtk3 { --theme-base: #102030; --bar-height: 60px; }"}));
        for (const theme of [1, 2]) await w.tell("frame", {theme});
        await ground("rgb(16, 32, 48)");
        assert.equal(await page.locator("rag-navbar").evaluate((el) => el.getBoundingClientRect().height), 60);
    });

    await t.test("a Mac: room for the system's buttons, and what its menu bar asks for", async () => {
        const w = await openWindow(url, "mac");
        const {page} = w;
        assert.equal(await page.locator(".window-buttons:visible").count(), 0);
        assert.ok(((await page.getByRole("button", {name: "Sessions"}).boundingBox())?.x ?? 0) >= 80);
        await w.tell("action", "newTab");
        await page.locator("rag-tabbar .tab").nth(1).waitFor();
        await page.getByRole("button", {name: "Menu"}).click();
        assert.match(await page.getByRole("menuitem").first().innerText(), /^New Tab\s+⌘T$/);
    });

    await t.test("in WebKit, which can't say what moves the window, the page does", async () => {
        const w = await openWindow(url, "gnome", true);
        const {page} = w;
        // Dragged, even by a button, it moves the window, and does nothing else.
        const home = await page.getByRole("button", {name: "New tab"}).boundingBox();
        await w.drag([home.x + 10, home.y + 10], [home.x + 30, home.y + 10]);
        assert.deepEqual(await w.asked("wails:drag"), ["wails:drag"]);
        assert.equal(await w.tabs.count(), 1);
    });

    await t.test("a window the app says is in use looks so, though its page is without the keyboard", async () => {
        const w = await openWindow(url, "gnome", true);
        const {page} = w;
        const unfocused = () => page.evaluate(() => document.documentElement.classList.contains("unfocused"));
        await page.evaluate(() => {
            document.hasFocus = () => false;
            dispatchEvent(new Event("blur"));
        });
        assert.equal(await unfocused(), true);
        await w.tell("frame", {active: true});
        await page.evaluate(() => dispatchEvent(new Event("blur")));
        assert.equal(await unfocused(), false);
        await w.tell("frame", {active: false});
        assert.equal(await unfocused(), true);
    });

    await t.test("in WebKit, the menus are the system's", async () => {
        const w = await openWindow(url, "gnome", true);
        const {page} = w;
        const last = async () => JSON.parse((await w.asked("menu:")).at(-1)?.slice(5) ?? "null");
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
        await w.tell("menu", 0);
        await w.tell("menu", null);
        assert.equal(await button.getAttribute("aria-expanded"), "false");
        await w.tabs.nth(1).waitFor();
        // Where the user right-clicks, of the tab there.
        await w.idle();
        await w.tabs.first().click({button: "right", position: {x: 30, y: 10}});
        const tab = await last();
        assert.deepEqual([tab.width, tab.height], [0, 0]);
        await w.tell("menu", tab.items.findIndex((i) => i?.text === "Close Tab"));
        await w.tabs.nth(1).waitFor({state: "detached"});
    });
});
