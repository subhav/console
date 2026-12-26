// The user's settings: their file, and the windows that follow it.
import {test} from "node:test";
import assert from "node:assert/strict";
import {chmodSync, existsSync, readFileSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {open, openWindow, skip, startServer, tempDir} from "./harness.js";

test("settings", {skip}, async (t) => {
    const config = tempDir("config");
    // What the desktop opens a file with.
    const bin = tempDir("bin");
    const opened = join(bin, "opened");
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
    const change = (/** @type {object} */ changes) => page.evaluate(async (changes) => (await import(/** @type {any} */ ("/src/settings-file.js"))).changeSettings(changes), changes);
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
        const launch = await page.evaluate(() => String(new URLSearchParams({token: sessionStorage.token, server: sessionStorage.server, app: "tab"})));
        await other.goto(`${new URL("/", page.url())}#${launch}`);
        await other.locator(".current .cm-editor").waitFor();
        await change({font: "Hack", fontSize: 15, prompt: ["venv"]});
        await looks("15px Hack");
        await looks("15px Hack", other);
        await other.close();
        assert.deepEqual(JSON.parse(readFileSync(file, "utf8")), {font: "Hack", fontSize: 15, prompt: ["venv"]});
        await page.locator(".current .states", {hasText: "blue"}).waitFor();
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
        await page.locator("rag-toast.shown", {hasText: "settings.json: fontSize can’t be that"}).waitFor();
        await looks('13px "Ubuntu Mono"');
    });

    await t.test("are changed in a dialog, whose controls are named for them", async () => {
        writeFileSync(file, '{"fontSize": 14, "prompt": ["git"], "later": 1}');
        await page.keyboard.press("Control+,");
        await page.keyboard.press("Control+,"); // there's one already
        const dialog = page.getByRole("dialog", {name: "Preferences"});
        const saved = () => JSON.parse(readFileSync(file, "utf8"));
        await dialog.waitFor();
        await page.evaluate(() => dispatchEvent(new Event("focus")));
        const [font, size] = [dialog.getByLabel("Font"), dialog.getByLabel("Size")];
        await page.waitForFunction(() => /** @type {any} */ (document.forms.namedItem("settings")).fontSize.value === "14"); // edited meanwhile
        assert.equal(await dialog.getByLabel("Git branch").isChecked(), true);

        await dialog.getByLabel("Python environment").click();
        await page.locator(".current .states", {hasText: "blue"}).waitFor();
        await font.fill("Hack");
        await font.press("Enter");
        await looks("14px Hack");
        await size.focus();
        await size.press("ArrowUp");
        await looks("15px Hack");
        assert.deepEqual(saved(), {font: "Hack", fontSize: 15, later: 1, prompt: ["git", "venv"]});

        // Not to what it can't be. The usual leaves the file.
        await size.fill("99");
        await size.press("Enter");
        assert.equal(saved().fontSize, 15);
        await size.fill("13");
        await dialog.getByLabel("Git branch").click();
        await dialog.getByLabel("Python environment").click();
        await looks("13px Hack");
        await page.waitForFunction(() => !document.querySelector(".current .states"));
        assert.deepEqual(saved(), {font: "Hack", later: 1});

        await dialog.getByRole("button", {name: "settings.json"}).click();
        for (let i = 0; i < 50 && !existsSync(opened); i++) await page.waitForTimeout(20);
        assert.equal(readFileSync(opened, "utf8").trim(), file);
        await edit("{oops");
        await dialog.getByRole("status").filter({hasText: "settings.json: invalid character"}).waitFor();
        // What's typed holds, closed however.
        await edit("{}");
        await looks('13px "Ubuntu Mono"');
        await font.fill("Inter");
        await page.keyboard.press("Escape");
        await dialog.waitFor({state: "hidden"});
        await looks("13px Inter");
        assert.equal(await page.locator("dialog").count(), 0);
    });

    await t.test("are there from the start, in a browser's tab too", async () => {
        writeFileSync(file, '{"fontSize": 20}');
        const {page} = await open(url);
        assert.match(await text(page), /^20px/);
        await page.keyboard.press("Control+,");
        await page.getByRole("dialog", {name: "Preferences"}).waitFor();
    });
});
