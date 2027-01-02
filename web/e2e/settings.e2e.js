// The user's settings: their file, and the windows that follow it.
import {test} from "node:test";
import assert from "node:assert/strict";
import {chmodSync, existsSync, mkdirSync, readFileSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {open, openWindow, skip, startServer, tempDir} from "./harness.js";

test("settings", {skip}, async (t) => {
    const config = tempDir("config");
    // What the desktop opens a file with.
    const bin = tempDir("bin");
    const opened = join(bin, "opened");
    const FONTS = ["Hack", "JetBrains Mono"];
    writeFileSync(join(bin, "fc-list"), `#!/bin/sh\necho "Type 1:Old\n${FONTS.map((f) => `TrueType:${f}`).reverse().join("\n")}"\n`);
    chmodSync(join(bin, "fc-list"), 0o755);
    writeFileSync(join(bin, "xdg-open"), `#!/bin/sh\necho "$1" > ${opened}\n`);
    chmodSync(join(bin, "xdg-open"), 0o755);
    const {url} = await startServer({env: {XDG_CONFIG_HOME: config, VIRTUAL_ENV: "/tmp/blue", PATH: `${bin}:${process.env.PATH}`}});
    const file = join(config, "raggedy-console", "settings.json");
    const w = await openWindow(url, "gnome");
    const {page} = w;
    /** How a console's text looks. @param {import("playwright").Page} page */
    const text = (page) => page.locator(".current .cm-editor").first().evaluate((el) => {
        const {fontFamily, fontSize} = getComputedStyle(el);
        return `${fontSize} ${fontFamily.split(",")[0]}`;
    });
    /** @param {string} json as an editor would, in another window */
    const edit = async (json) => {
        writeFileSync(file, json);
        await page.evaluate(() => dispatchEvent(new Event("focus")));
    };
    const change = (/** @type {object} */ changes) => page.evaluate(async (changes) => (await import(/** @type {any} */ ("/src/app/settings-file.js"))).changeSettings(changes), changes);
    const looks = (/** @type {string} */ want, on = page) => on.waitForFunction((want) => {
        const {fontFamily, fontSize} = getComputedStyle(/** @type {Element} */ (document.querySelector(".current .cm-editor")));
        return `${fontSize} ${fontFamily.split(",")[0]}` === want;
    }, want);

    await t.test("are as usual with no file, and leave none", async () => {
        assert.equal(await text(page), "13px ui-monospace");
        assert.equal(existsSync(file), false);
        // The desktop's font is the usual, and not the user's choice here.
        await w.tell("frame", {mono: "Ubuntu Mono"});
        await looks('13px "Ubuntu Mono"');
    });

    await t.test("are kept in a file, and hold in every window", async () => {
        const other = await page.context().newPage();
        const launch = await page.evaluate(() => String(new URLSearchParams({token: JSON.parse(sessionStorage.launch).token, app: "tab"})));
        await other.goto(`${new URL("/", page.url())}#${launch}`);
        await other.locator(".current .cm-editor").waitFor();
        await change({font: "Hack", fontSize: 15, status: ["venv"], statusIn: "prompt"});
        await looks("15px Hack");
        await looks("15px Hack", other);
        await other.close();
        assert.deepEqual(JSON.parse(readFileSync(file, "utf8")), {font: "Hack", fontSize: 15, status: ["venv"], statusIn: "prompt"});
        await page.locator(".current .states", {hasText: "blue"}).waitFor();
    });

    await t.test("say what shell a session has, and that it goes on", async () => {
        await change({folder: "/", shell: "sh", keepSessions: "always"}); // the folder is this console's -dir, over that
        const /** @type {string[]} */ ids = [];
        const list = async () => (await (await fetch(`${new URL("/sessions", url)}?token=${/token=([^&]*)/.exec(url)?.[1]}`)).json());
        for (const run of [true, false]) {
            const c = await open(url);
            const {page: one} = c;
            await one.waitForFunction(() => /** @type {any} */ (document.querySelector("rag-console")).session.dir);
            ids.push(await one.evaluate(() => /** @type {any} */ (document.querySelector("rag-console")).session.id));
            if (run) {
                await c.run("pwd; echo $0");
                await c.idle();
                assert.match(await one.locator(".cells").innerText(), /\/project\n(.*\/)?sh\n/);
            }
            await one.close();
        }
        // Not a shell that nothing was run in.
        let sessions = [];
        for (let i = 0; i < 100; i++) {
            sessions = (await list()).sessions.filter((/** @type {{id: string}} */ s) => ids.includes(s.id));
            if (sessions.length === 2 && sessions.every((/** @type {{attached: boolean}} */ s) => !s.attached)) break;
            await page.waitForTimeout(50);
        }
        assert.deepEqual(ids.map((id) => Boolean(sessions.find((/** @type {{id: string}} */ s) => s.id === id)?.closing)), [false, true]);
        // Nor one whose tab is closed, though it's the last, and the window goes with it.
        const c = await openWindow(url, "gnome");
        await c.run("true");
        await c.idle();
        const id = await c.page.evaluate(() => /** @type {any} */ (document.querySelector("rag-console")).session.id);
        await c.page.keyboard.press("Control+w");
        await c.asks("close");
        await c.page.close();
        const closing = async () => (await list()).sessions.every((/** @type {{id: string, closing?: boolean}} */ s) => s.id !== id || s.closing);
        for (let i = 0; i < 100 && !await closing(); i++) await page.waitForTimeout(50);
        assert.ok(await closing());
        const {shells, shell} = await list();
        assert.ok(shell === "sh" && shells.includes("bash"), `${shell} of ${shells}`);
        await change({folder: null, shell: null, keepSessions: null});
    });

    await t.test("size what zooming goes back to", async () => {
        await page.keyboard.press("Control+=");
        await looks("16px Hack");
        await page.keyboard.press("Control+0");
        await looks("15px Hack");
    });

    await t.test("follow the file as it's edited, but not into a mistake", async () => {
        await edit('{"fontSize": 18}');
        await looks('18px "Ubuntu Mono"');
        assert.equal(await page.locator(".current .states").count(), 0);
        await edit('{"fontSize": 18,}');
        await page.locator("rag-toast.shown", {hasText: "settings.json: invalid character"}).waitFor();
        assert.equal(await text(page), '18px "Ubuntu Mono"');
        await edit('{"fontSize": "big"}');
        await page.locator("rag-toast.shown", {hasText: "settings.json: invalid value for fontSize"}).waitFor();
        await looks('13px "Ubuntu Mono"');
    });

    await t.test("are changed in a window of their own, whose controls are named for them", async () => {
        // The app opens it for its own windows.
        await page.keyboard.press("Control+,");
        assert.equal(await page.evaluate(() => /** @type {any} */ (window).asked.at(-1)), "settings");
        // A browser's page does itself, and there's one.
        writeFileSync(file, '{"fontSize": 14, "status": ["git"], "statusIn": "prompt", "later": 1}');
        const tab = await page.context().newPage();
        await tab.goto(url);
        await tab.locator(".current .cm-content").click();
        const popup = tab.waitForEvent("popup");
        await tab.keyboard.press("Control+,");
        const own = await popup;
        const [font, size] = [own.getByLabel("Font"), own.getByLabel("Size")];
        const choose = async (/** @type {import("playwright").Locator} */ select, /** @type {string} */ name) => {
            await select.press("ArrowDown");
            await own.getByRole("menuitemradio", {name, exact: true}).click();
        };
        const saved = () => JSON.parse(readFileSync(file, "utf8"));
        await own.getByRole("heading", {name: "General"}).waitFor();
        assert.equal(await own.title(), "Settings");
        assert.equal(await size.inputValue(), "14");
        // Its groups are listed at the side, for the arrow keys too.
        const group = (/** @type {string} */ name, exact = false) => own.getByRole("radio", {name, exact});
        assert.equal(await own.getByLabel("Git branch").isVisible(), false);
        await group("General").focus();
        await own.keyboard.press("ArrowDown");
        await own.keyboard.press("ArrowDown");
        assert.equal(await own.getByLabel("Light theme").isVisible(), true);
        await own.keyboard.press("ArrowDown");
        await own.keyboard.press("ArrowDown");
        assert.equal(await own.getByLabel("Git branch").isChecked(), true);
        assert.equal(await font.isVisible(), false);

        await own.getByLabel("Python virtual environment").click();
        await page.locator(".current .states", {hasText: "blue"}).waitFor();
        await group("Text").click();
        // Of the fonts there are: the file may name another.
        await font.press("ArrowDown");
        assert.deepEqual((await own.getByRole("menuitemradio").allInnerTexts()), ["Default", ...FONTS]);
        await own.keyboard.press("Escape");
        await choose(font, "Hack");
        await looks("14px Hack");
        await size.focus();
        await size.press("ArrowUp");
        await looks("15px Hack");
        await looks("15px Hack", tab);
        assert.deepEqual(saved(), {font: "Hack", fontSize: 15, later: 1, status: ["git", "venv"], statusIn: "prompt"});

        // Not to what it can't be. The usual leaves the file.
        await size.fill("99");
        await size.press("Enter");
        assert.equal(saved().fontSize, 15);
        await size.fill("13");
        await group("Shell status").click();
        await own.getByLabel("Git branch").click();
        await own.getByLabel("Python virtual environment").click();
        await looks("13px Hack");
        await page.waitForFunction(() => !document.querySelector(".current .states"));
        assert.deepEqual(saved(), {font: "Hack", later: 1, status: [], statusIn: "prompt"});
        // Shown in the address bar, or at the prompt: not in both.
        const bar = page.locator("rag-navbar .states", {hasText: "blue"});
        assert.equal(await bar.count(), 0);
        await own.getByLabel("Python virtual environment").click();
        await page.locator(".current .states", {hasText: "blue"}).waitFor();
        // A drop-down's list is ours, over a plain select.
        await own.getByLabel("Show in").press("ArrowDown");
        await own.getByRole("menuitemradio", {name: "Prompt", checked: true}).press("Escape"); // the list only
        await own.getByRole("menuitemradio").first().waitFor({state: "hidden"});
        await own.getByLabel("Show in").press("ArrowDown");
        await own.getByRole("menuitemradio", {name: "Prompt", checked: true}).press("ArrowUp");
        await own.keyboard.press("Enter");
        await bar.waitFor();
        assert.equal(await page.locator(".current .states").count(), 0);
        assert.deepEqual(saved(), {font: "Hack", later: 1, status: ["venv"]});

        // What's tried is only there once it's on.
        const items = async () => {
            await page.getByRole("button", {name: "Menu", exact: true}).click();
            const items = await page.locator("rag-menu:popover-open .item .text").allInnerTexts();
            await page.keyboard.press("Escape");
            return items;
        };
        assert.ok(!(await items()).includes("New Agent Tab"));
        await group("Experiments").click();
        await own.getByLabel("Agents").click();
        await page.locator(".current").hover();
        await page.waitForFunction(async () => (await import(/** @type {any} */ ("/src/app/settings-file.js"))).trying("agents"));
        assert.ok((await items()).includes("New Agent Tab"));
        // Phones need an address too.
        assert.equal(await own.getByLabel("Address for phones").count(), 0);
        await own.getByLabel("Phones", {exact: true}).click();
        await own.getByLabel("Address for phones").fill("https://devbox.example");
        await own.getByLabel("Address for phones").press("Tab");
        await page.waitForFunction(async () => (await import(/** @type {any} */ ("/src/app/settings-file.js"))).settings.phoneAddress);
        await own.waitForFunction(async () => (await import(/** @type {any} */ ("/src/app/settings-file.js"))).settings.phoneAddress);
        await own.getByLabel("Address for phones").fill("");
        await own.getByLabel("Address for phones").press("Tab");
        await own.waitForFunction(async () => !(await import(/** @type {any} */ ("/src/app/settings-file.js"))).settings.phoneAddress);
        await own.getByLabel("Phones", {exact: true}).click();
        await own.getByLabel("Address for phones").waitFor({state: "detached"});
        await own.getByLabel("Agents").click();
        await page.waitForFunction(async () => !(await import(/** @type {any} */ ("/src/app/settings-file.js"))).trying("agents"));
        assert.deepEqual(saved(), {font: "Hack", later: 1, status: ["venv"]});

        await own.getByRole("button", {name: "Open settings.json"}).click();
        for (let i = 0; i < 50 && !existsSync(opened); i++) await page.waitForTimeout(20);
        assert.equal(readFileSync(opened, "utf8").trim(), file);
        // As it's edited, it says so, and what's wrong with it.
        writeFileSync(file, "{oops");
        await own.evaluate(() => dispatchEvent(new Event("focus")));
        await own.getByRole("status").filter({hasText: "settings.json: invalid character"}).waitFor();
        // Then nothing can be saved, and a control goes back to what is set.
        const agents = own.getByLabel("Agents");
        await agents.click();
        await own.waitForFunction(() => !(/** @type {HTMLInputElement} */ (document.querySelector("[value=agents]"))).checked);
        assert.equal(readFileSync(file, "utf8"), "{oops");
        await edit("{}");
        await looks('13px "Ubuntu Mono"');
        await own.evaluate(() => dispatchEvent(new Event("focus")));
        await own.waitForFunction(() => /** @type {any} */ (document.forms.namedItem("settings")).font.value === "");
        await edit('{"font": "Elsewhere"}');
        await own.evaluate(() => dispatchEvent(new Event("focus")));
        await own.waitForFunction(() => /** @type {any} */ (document.forms.namedItem("settings")).font.value === "Elsewhere");
        await edit("{}");

        // Asked for again, it's the same one. What's typed holds, as it's closed.
        await tab.keyboard.press("Control+,");
        assert.equal(tab.context().pages().length, 3);
        await group("Shell", true).click();
        await own.getByLabel("Starting folder").fill("~/src ");
        const closed = own.waitForEvent("close");
        await own.keyboard.press("Escape").catch(() => {}); // it may be gone before the key is up
        await closed;
        for (let i = 0; i < 50 && saved().folder !== "~/src"; i++) await page.waitForTimeout(20);
        assert.equal(saved().folder, "~/src");
    });

    await t.test("name the host windows open on, and several shells, for the first a host has", async () => {
        await edit('{"host": "devbox", "shell": ["nosuchsh", "sh"]}');
        const w = await open(url);
        const tab = w.page;
        await w.run("echo $0");
        await w.idle();
        assert.match(await tab.locator(".cells").innerText(), /\n(.*\/)?sh\n/);
        const popup = tab.waitForEvent("popup");
        await tab.keyboard.press("Control+,");
        const own = await popup;
        await own.locator("select[name=shell] option", {hasText: "nosuchsh, sh"}).waitFor({state: "attached"});
        assert.deepEqual(await own.evaluate(() => [...document.querySelectorAll("select")].filter((s) => ["host", "shell"].includes(s.name)).map((s) => s.value)), ["devbox", "nosuchsh,sh"]);
        await own.close();
        await tab.close();
    });

    await t.test("have a window of a plain color, where a console's is clear", async () => {
        const {page} = await openWindow(`${url}&material=mica`, "windows");
        const behind = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
        assert.equal(await behind(), "rgba(0, 0, 0, 0)");
        await page.goto(`${new URL("/?settings", page.url())}`);
        await page.getByRole("heading", {name: "General"}).waitFor();
        assert.ok(await page.evaluate(() => document.documentElement.classList.contains("mica")));
        assert.equal(await behind(), "rgb(243, 243, 243)");
        // The sidebar is the consoles' windows' alone.
        await page.getByText("Experiments").first().click();
        await page.getByLabel("Sidebar and split tabs").click();
        await page.waitForFunction(async () => (await import(/** @type {any} */ ("/src/app/settings-file.js"))).trying("sidebar"));
        assert.equal(await behind(), "rgb(243, 243, 243)");
        assert.equal(await page.evaluate(() => document.documentElement.classList.contains("trying-layout")), false);
        await page.getByLabel("Sidebar and split tabs").click();
        await page.waitForFunction(async () => !(await import(/** @type {any} */ ("/src/app/settings-file.js"))).trying("sidebar"));
        await page.close();
    });

    await t.test("may tint a solid title bar with the accent color, and never Mica", async () => {
        const start = `${url}&accent=${encodeURIComponent("#258292")}`;
        const w = await openWindow(`${start}&material=mica`, "windows");
        const {page} = w;
        const cdp = await page.context().newCDPSession(page);
        /** @param {"reduce" | "no-preference"} value as Windows' transparency effects are off, or on */
        const transparency = (value) => cdp.send("Emulation.setEmulatedMedia", {features: [{name: "prefers-reduced-transparency", value}]});
        /** The bar's color, as it's drawn, about. @param {number[]} want */
        const shows = (...want) => page.waitForFunction((want) => {
            const c = /** @type {CanvasRenderingContext2D} */ (document.createElement("canvas").getContext("2d"));
            c.fillStyle = getComputedStyle(/** @type {Element} */ (document.querySelector("rag-tabbar"))).backgroundColor;
            c.fillRect(0, 0, 1, 1);
            const drawn = c.getImageData(0, 0, 1, 1).data;
            return want.every((v, i) => Math.abs(v - drawn[i]) < 3);
        }, want);
        const mica = [0, 0, 0, 0], tinted = [212, 225, 228, 255];
        await transparency("no-preference");
        const own = await page.context().newPage();
        await own.goto(start);
        await own.goto(`${new URL("/?settings", own.url())}`);
        await own.getByText("Colors", {exact: true}).first().click();
        const tint = own.getByLabel("Tint title bar when transparency is off");
        for (const on of [false, true]) {
            if (on) await tint.click();
            await page.waitForFunction((on) => document.documentElement.classList.contains("accent-title-bar") === on, on);
            await shows(...mica);
            await w.tell("frame", {energySaver: true});
            await shows(...on ? tinted : mica); // Windows draws its gray behind it
            await w.tell("frame", {energySaver: false});
            await shows(...mica);
            await transparency("reduce");
            await shows(...on ? tinted : mica);
            await w.tell("frame", {active: false});
            await shows(...mica);
            await w.tell("frame", {active: true});
            await shows(...on ? tinted : mica);
            await transparency("no-preference");
            await shows(...mica);
        }
        // With no Mica at all, as on Windows 10.
        const plain = await openWindow(start, "windows");
        await shows(...mica);
        assert.equal(await plain.page.evaluate(() => document.documentElement.matches(".accent-title-bar:not(.mica)")), true);
        await plain.page.close();
        await tint.click();
        await own.close();
        await page.close();
    });

    await t.test("have drop-downs of ours, and never the browser's too", async () => {
        const {page} = await openWindow(url, "windows");
        await page.goto(`${new URL("/?settings", page.url())}`);
        const select = page.getByLabel("Open files in"), list = page.locator("rag-menu:popover-open");
        /** @type {Record<string, () => Promise<void>>} */
        const ways = {
            "a click": () => select.click(),
            "a click on its label": () => page.getByText("Open files in").click({position: {x: 5, y: 5}}),
            "F4": () => select.press("F4"),
            "Space": () => select.press("Space"),
        };
        for (const [way, open] of Object.entries(ways)) {
            await open();
            await list.locator(".item:focus").waitFor();
            assert.equal(await select.evaluate((el) => el.matches(":open")), false, way);
            await page.keyboard.press("Escape");
            await list.waitFor({state: "hidden"});
        }
        await page.close();
    });

    await t.test("may be light or dark, whatever the system is, and have lines closer", async () => {
        const look = () => page.evaluate(() => ({
            dark: document.documentElement.classList.contains("dark"),
            text: getComputedStyle(/** @type {Element} */ (document.querySelector(".current .cm-editor"))).color,
            line: parseFloat(getComputedStyle(/** @type {Element} */ (document.querySelector(".current .cm-editor"))).lineHeight),
        }));
        await edit("{}");
        await looks('13px "Ubuntu Mono"');
        const light = await look();
        assert.equal(light.dark, false);
        await change({appearance: "dark", lineSpacing: 2});
        const dark = await look();
        assert.deepEqual([dark.dark, dark.line], [true, 26]);
        assert.notEqual(dark.text, light.text);
        await page.emulateMedia({colorScheme: "dark"});
        await change({appearance: "light", lineSpacing: null});
        assert.deepEqual(await look(), light);
        await change({appearance: null});
        assert.equal((await look()).text, dark.text);
        await page.emulateMedia({colorScheme: "light"});
        await page.waitForFunction(() => !document.documentElement.classList.contains("dark"));
    });

    await t.test("have the tab bar there with one tab, or not", async () => {
        for (const look of ["windows", "gnome", "mac"]) {
            await edit("{}");
            const {page, ask} = {page: (await openWindow(url, look)).page, ask: async (/** @type {boolean} */ on) => {
                await edit(JSON.stringify({alwaysShowTabBar: on}));
                await page.evaluate(() => dispatchEvent(new Event("focus")));
                await page.waitForFunction((on) => document.documentElement.classList.contains("always-tab-bar") === on, on);
            }};
            const bar = page.locator("rag-tabbar"), add = page.locator(":is(.new, rag-tabbar .add):visible"), close = page.locator(".window-buttons .close:visible");
            assert.equal(await bar.isVisible(), look === "windows");
            for (const on of [true, false]) {
                await ask(on);
                assert.equal(await bar.isVisible(), on, look);
                assert.equal(await add.count(), 1, `${look}: one button for a new tab`);
                assert.equal(await close.count(), look === "mac" ? 0 : 1, `${look}: one to close the window`);
            }
            await page.close();
        }
        await edit("{}");
    });

    await t.test("may choose a theme, for the light and for the dark, and colors over it", async () => {
        /** The backgrounds of the console and of the window's bar. */
        const shows = (/** @type {string[]} */ ...want) => page.waitForFunction((want) => {
            const of = (/** @type {string} */ name) => {
                const el = document.body.appendChild(document.createElement("i"));
                el.style.color = `color-mix(in srgb, var(${name}) 100%, transparent)`;
                const c = document.createElement("canvas").getContext("2d");
                if (!c) return "";
                c.fillStyle = getComputedStyle(el).color;
                c.fillRect(0, 0, 1, 1);
                el.remove();
                return [...c.getImageData(0, 0, 1, 1).data].slice(0, 3).join();
            };
            return [of("--bg"), of("--window-bg")].join(" ") === want.join(" ");
        }, want);
        const own = join(config, "raggedy-console", "themes");
        mkdirSync(own);
        writeFileSync(join(own, "Mine.json"), '{"colors": {"editor.background": "#fee"}} // mine');

        await shows("255,255,255", "250,250,250");
        await change({lightTheme: "Mine", darkTheme: "Monokai"});
        await shows("255,238,238", "250,233,234");
        await page.emulateMedia({colorScheme: "dark"});
        await shows("39,40,34", "44,45,39");
        await change({colors: {"editor.background": "#000000"}});
        await shows("0,0,0", "6,6,6");
        await change({colors: null, darkTheme: "Mine"}); // which isn't one
        await page.locator("rag-toast.shown", {hasText: "Mine is a light theme"}).waitFor();
        await shows("29,29,32", "34,34,37");
        await change({darkTheme: "None"});
        await page.locator("rag-toast.shown", {hasText: "Couldn't read the theme None: there's no None.json"}).waitFor();
        await page.emulateMedia({colorScheme: "light"});
        await shows("255,238,238", "250,233,234");

        // The settings' window has those there are, and isn't in one itself.
        const set = await page.context().newPage();
        await set.goto(url);
        await set.locator(".current .cm-editor").waitFor(); // which keeps the token
        await set.goto(`${new URL("/?settings", set.url())}`);
        await set.getByText("Colors", {exact: true}).first().click();
        await set.getByLabel("Light theme").press("ArrowDown");
        await set.getByRole("menuitemradio", {name: "Mine", checked: true}).waitFor();
        assert.deepEqual(await set.getByRole("menuitemradio").allInnerTexts(), ["Default", "Mine", "Solarized Light"]);
        await set.getByRole("menuitemradio", {name: "Default"}).click();
        await shows("255,255,255", "250,250,250");
        assert.equal(await set.evaluate(() => document.documentElement.classList.contains("themed")), false);
    });

    await t.test("are there from the start, in a browser's tab too", async () => {
        writeFileSync(file, '{"fontSize": 20}');
        assert.match(await text((await open(url)).page), /^20px/);
    });
});
