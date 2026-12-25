// Links in the app's window: their menus, and what they open in.
import {once} from "node:events";
import {existsSync, readFileSync, rmSync, writeFileSync} from "node:fs";
import {createServer} from "node:http";
import {join} from "node:path";
import {test} from "node:test";
import assert from "node:assert/strict";
import {startApp, open, openWindow, fakeSSH, skip} from "./harness.js";

test("a link's menu: what it opens in, a click's first", {skip}, async (t) => {
    /** @param {string[]} args @param {Record<string, string>} [env] */
    const start = async (args, env) => {
        // What each program was last run with, in ran.
        const {bin} = fakeSSH();
        const ran = join(bin, "ran");
        const fake = (/** @type {string} */ name) =>
            writeFileSync(join(bin, name), `#!/bin/sh\nprintf '%s\\n' ${name} "$@" > ${ran}.new; mv ${ran}.new ${ran}\n`, {mode: 0o755});
        fake("code");
        const opened = () => existsSync(ran);
        const last = async () => {
            for (let i = 0; i < 100 && !existsSync(ran); i++) await new Promise((r) => setTimeout(r, 20));
            const [name, ...args] = readFileSync(ran, "utf8").trim().split("\n");
            rmSync(ran);
            return [name, ...args.map((arg) => arg.replace(/^\/.*\//, ""))];
        };
        const w = await openWindow((await startApp({bin, args, env: {VISUAL: "", EDITOR: "", WSL_DISTRO_NAME: "", ...env}})).url);
        fake("xdg-open"); // in place of startApp's
        await w.idle();
        await w.run("cd; touch 'a&b.go'; printf '\\e]8;;file://%s/a%%26b.go#12:5\\e\\\\line\\e]8;;\\e\\\\ \\e]8;;file://%s/a%%26b.go\\e\\\\file\\e]8;;\\e\\\\ https://a.test/\\n' $PWD $PWD");
        const link = (/** @type {string} */ text) => w.front.locator("a.link", {hasText: text});
        return {
            ...w, link, last, opened,
            /** @param {string} text */
            async menu(text) {
                await link(text).click({button: "right"});
                return w.page.locator("rag-menu:popover-open .item .text").allInnerTexts();
            },
            choose: (/** @type {string} */ name) => w.page.getByRole("menuitem", {name, exact: true}).click(),
        };
    };

    await t.test("here", async () => {
        const w = await start([]);
        assert.deepEqual(await w.menu("line"), ["Open in VS Code", "Open", "Open in side panel", "Copy path"]);
        await w.choose("Open");
        assert.deepEqual(await w.last(), ["xdg-open", "a&b.go"]);
        await w.link("line").click();
        assert.deepEqual(await w.last(), ["code", "--goto", "a&b.go:12:5"]);
        assert.deepEqual(await w.menu("file"), ["Open", "Open in VS Code", "Open in side panel", "Copy path"]);
        await w.choose("Open in VS Code");
        assert.deepEqual(await w.last(), ["code", "--goto", "a&b.go"]);
        await w.link("file").click();
        assert.deepEqual(await w.last(), ["xdg-open", "a&b.go"]);
        assert.deepEqual(await w.menu("https"), ["Open", "Copy link"]);
        await w.choose("Open");
        assert.deepEqual(await w.asked("open:"), ["open:https://a.test/"]);
        assert.deepEqual(w.errors, []);
    });

    await t.test("a program, once asked", async () => {
        const w = await start([]);
        await w.run("printf '#!/bin/sh\\n' > tool; chmod +x tool; ln -s tool notes.txt; printf '\\e]8;;file://%s/notes.txt\\e\\\\my notes\\e]8;;\\e\\\\\\n' $PWD");
        const dialog = w.page.getByRole("alertdialog", {name: "Open \u201ctool\u201d?"});
        await w.link("my notes").click();
        assert.match(await dialog.locator(".detail").innerText(), /^\/.*\/tool$/);
        await w.page.keyboard.press("Enter"); // Cancel
        await dialog.waitFor({state: "detached"});
        await w.link("my notes").click();
        await dialog.waitFor();
        await w.page.keyboard.press("Escape");
        await dialog.waitFor({state: "detached"});
        assert.equal(w.opened(), false);
        assert.deepEqual((await w.menu("my notes"))[0], "Open");
        await w.choose("Open");
        await dialog.getByRole("button", {name: "Open"}).click();
        assert.deepEqual(await w.last(), ["xdg-open", "tool"]);
        assert.equal(await dialog.count(), 0);
        assert.deepEqual(w.errors, []);
    });

    await t.test("a script in WSL, as text", async () => {
        const w = await start([], {WSL_DISTRO_NAME: "Debian"});
        await w.run("touch a.PY; printf '\\e]8;;file://%s/a.PY\\e\\\\script\\e]8;;\\e\\\\\\n' $PWD");
        await w.link("script").click();
        assert.deepEqual(await w.last(), ["code", "--goto", "a.PY"]);
        assert.deepEqual(await w.menu("script"), ["Open in VS Code", "Open", "Open in side panel", "Copy path"]);
        await w.choose("Open");
        await w.page.getByRole("alertdialog").waitFor();
        assert.deepEqual(w.errors, []);
    });

    await t.test("on another host, in VS Code here", async () => {
        const w = await start(["-ssh", "devbox"]);
        await w.page.evaluate(() => {
            // As there, with no display.
            Object.assign(/** @type {any} */ (document.querySelector("rag-console")).session, {desktop: false, editor: ""});
        });
        assert.deepEqual(await w.menu("line"), ["Open in side panel", "Open in VS Code", "Copy path"]);
        await w.choose("Open in VS Code");
        assert.deepEqual(await w.last(), ["code", "--remote", "ssh-remote+devbox", "--goto", "a&b.go:12:5"]);
        assert.deepEqual(w.errors, []);
    });
});

test("a web page on another host's localhost opens here", {skip}, async () => {
    // The host is this machine, so the port is taken here.
    const site = createServer((req, res) => res.end(`page ${req.url}`)).listen(0, "127.0.0.1");
    await once(site, "listening");
    const {port} = /** @type {import("node:net").AddressInfo} */ (site.address());
    const {bin} = fakeSSH();
    const w = await openWindow((await startApp({bin, args: ["-ssh", "devbox"]})).url);
    const toast = w.page.locator("rag-toast");
    const opened = async () => (await w.asked("open:")).at(-1)?.slice("open:".length) ?? "";
    await w.idle();

    await w.run(`echo http://0.0.0.0:${port}/a?b`);
    await w.front.locator("a.link.web").click();
    await toast.getByText(`Forwarding port ${port} from devbox, as `).waitFor();
    const url = new URL(await opened());
    assert.equal(url.hostname, "localhost");
    assert.notEqual(url.port, String(port));
    assert.equal(await (await fetch(url)).text(), "page /a?b");

    // While it's forwarded there's a button, whose list has it: to open as it was, or to stop.
    const button = w.page.getByRole("button", {name: `Forwarding port ${port} from devbox`});
    await button.click();
    const row = w.page.locator("#ports .choice");
    assert.match(await row.innerText(), new RegExp(`^localhost:${url.port}\\s+from port ${port}`));
    await row.click();
    assert.equal(await w.page.locator("#ports").isVisible(), false);
    await w.page.waitForTimeout(200);
    assert.deepEqual(await w.asked("open:"), [`open:${url}`, `open:${url}`]);
    await button.click();
    await row.getByRole("button", {name: "Stop forwarding"}).click();
    await button.waitFor({state: "detached"});
    assert.equal(await w.page.locator("#ports").isVisible(), false);
    await assert.rejects(async () => {
        for (let i = 0; i < 50; i++) {
            await fetch(url);
            await w.page.waitForTimeout(50);
        }
    });

    // A page to sign in on goes back to one, which has to be the same port.
    await w.run(`$BROWSER 'https://a.test/sign-in?redirect_uri=http%3A%2F%2Flocalhost%3A${port}%2F'`);
    await toast.getByText(`Port ${port} is taken here`).waitFor();
    assert.match(await opened(), /^https:\/\/a\.test\/sign-in\?redirect_uri=/);

    site.close();
    site.closeAllConnections();
    await w.run(`echo http://localhost:${port}/`);
    await w.front.locator("a.link.web").last().click();
    await toast.getByText(`Nothing there is listening on port ${port}`).waitFor();
    assert.deepEqual(w.errors, []);
});
