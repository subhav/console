// Shortcuts, and hosts' colors.
import {test} from "node:test";
import assert from "node:assert/strict";
import {fakeSSH, openWindow, skip, startServer} from "./harness.js";

test("shortcuts", {skip}, async (t) => {
    const {url} = await startServer({
        bin: fakeSSH().bin, args: ["-app", "-ssh", "prod"], env: {SHELL: "/bin/bash"},
        settings: {shortcuts: [{name: "logs", host: "prod", folder: "/var/log", run: "echo in $PWD"}, {name: "notes", folder: "~/notes"}]},
    });
    const w = await openWindow(url);
    const {page, offered} = w;
    const star = page.getByRole("button", {name: "Shortcut", exact: true});
    const box = page.locator(".flyout");
    const items = page.locator("rag-menu:popover-open .item");
    const row = (name) => offered.filter({has: page.locator(".text", {hasText: new RegExp(`^${name}$`)})});
    await w.idle();
    await w.run("mkdir -p ~/a/src ~/b/src; cd ~/a/src");
    await w.addressed("~/a/src");
    await w.run("true");

    await t.test("the star saves the folder at once, and its box changes it", async () => {
        assert.equal(await star.getAttribute("aria-pressed"), "false");
        await star.click();
        await box.getByText("Shortcut added").waitFor();
        assert.equal(await box.getByLabel("Name").inputValue(), "src");
        await page.locator("rag-navbar .star.starred").waitFor();
        await page.keyboard.press("Escape");
        await box.waitFor({state: "detached"});
        await w.run("cd ~/b/src");
        await w.addressed("~/b/src");
        await star.click();
        assert.equal(await box.getByLabel("Name").inputValue(), "b/src", "that name's taken");
        await page.keyboard.type("other");
        await page.keyboard.press("Enter");
        await box.waitFor({state: "detached"});
        await star.click();
        await box.getByText("Shortcut", {exact: true}).waitFor();
        assert.equal(await box.getByLabel("Name").inputValue(), "other");
        await page.keyboard.type("dropped");
        await page.keyboard.press("Escape");
        await box.waitFor({state: "detached"});
        await page.keyboard.press("Alt+d");
        await row("other").waitFor();
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
    });

    await t.test("the list has those here, and then those anywhere", async () => {
        await page.keyboard.press("Alt+d");
        await row("logs").waitFor();
        assert.match(await row("logs").innerText(), /new tab/);
        assert.equal(await row("notes").count(), 0);
        assert.equal(await row("~/a/src").count(), 0, "it's there as the shortcut");
        await page.keyboard.press("Alt+d");
        await row("notes").waitFor();
        assert.match(await row("notes").innerText(), /This computer:~\/notes\s+new window/);
        await page.keyboard.type("no");
        await row("notes").waitFor();
        await page.keyboard.press("Enter");
        await w.asks("new:");
        const {to, dir} = await w.newWindow();
        assert.deepEqual([to ?? "", dir], ["", "~/notes"]);
    });

    await t.test("one to a folder goes there, and one with a command opens a tab, that runs it once", async () => {
        await page.keyboard.press("Alt+d");
        await page.keyboard.type("src");
        await row("logs").waitFor({state: "detached"}); // it's what's typed that's listed
        await row("src").click();
        await w.addressed("~/a/src");
        assert.equal(await w.tabs.count(), 1);
        await page.keyboard.press("Alt+d");
        await row("logs").click();
        await w.shows(2);
        await w.last.locator(".line", {hasText: "in /var/log"}).waitFor();
        await w.addressed("/var/log");
        assert.ok(!(await page.evaluate(() => sessionStorage.getItem("places") ?? "")).includes("echo in"));
    });

    await t.test("the new tab button's menu has them as they're named", async () => {
        await page.getByRole("button", {name: "New tab"}).click({button: "right"});
        const texts = await items.locator(".text").allInnerTexts();
        assert.deepEqual(texts.slice(2, 5), ["logs", "src", "other"]);
        await page.keyboard.press("Escape");
    });

    await t.test("a command can be saved", async () => {
        await w.run("echo hello there");
        await w.last.locator(".line", {hasText: "hello"}).click({button: "right", position: {x: 400, y: 5}});
        await items.filter({hasText: "Add shortcut"}).click();
        assert.equal(await box.getByLabel("Name").inputValue(), "echo hello");
        assert.equal(await box.getByLabel("Run first").inputValue(), "echo hello there");
        await box.getByRole("button", {name: "Remove"}).click();
        await box.waitFor({state: "detached"});
        await page.keyboard.press("Alt+d");
        await row("logs").waitFor();
        assert.equal(await row("echo hello").count(), 0);
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
    });

    await t.test("a host's color is wherever its name is", async () => {
        await page.locator("rag-navbar .host").click({button: "right"});
        await box.getByRole("radio", {name: "Red"}).click();
        await page.locator("rag-navbar .host[data-hue=red]").waitFor();
        await page.keyboard.press("Escape");
        await box.waitFor({state: "detached"});
        const other = await openWindow(url);
        await other.page.locator("rag-navbar .host[data-hue=red]").waitFor();
    });
});

test("console -shortcut opens its window at one", {skip}, async () => {
    const {url} = await startServer({
        bin: fakeSSH().bin, args: ["-app", "-shortcut", "my logs"], env: {SHELL: "/bin/bash"},
        settings: {shortcuts: [{name: "my logs", host: "devbox", folder: "/var/log", run: "echo in $PWD"}]},
    });
    const w = await openWindow(url);
    await w.last.locator(".line", {hasText: "in /var/log"}).waitFor();
    assert.match(await w.page.locator("rag-navbar .host").innerText(), /^devbox/);
});

test("shortcuts that can't be read aren't written over", {skip}, async () => {
    const {url} = await startServer({env: {SHELL: "/bin/bash"}, settings: {shortcuts: [{name: "no folder"}]}, args: ["-app"]});
    const w = await openWindow(url);
    await w.idle();
    await w.page.getByRole("button", {name: "Shortcut", exact: true}).click();
    await w.page.getByText("Couldn't save the shortcut").waitFor();
});
