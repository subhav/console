// Windows on other hosts, and sessions left running and attached to again.
import {execFileSync} from "node:child_process";
import {once} from "node:events";
import {mkdirSync, rmSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {test} from "node:test";
import assert from "node:assert/strict";
import {build, tempDir, startServer, startApp, open, openWindow, windowOf, sessions, fakeSSH, skip} from "./harness.js";

test("a window on another host", {skip}, async () => {
    const {url, env} = await startServer({bin: fakeSSH().bin, args: ["-app", "-ssh", "devbox"]});
    const w = await openWindow(url);
    const {page, address, offered} = w;
    const host = page.getByRole("button", {name: /^Host/});
    const selected = () => address.evaluate((el) => el.value.slice(el.selectionStart, el.selectionEnd));
    await w.idle();
    await w.run("cd; mkdir src; cd src");
    assert.match(await host.innerText(), /^devbox/);
    await w.addressed("~/src");
    // From the path, that's selected; from the host, all of it.
    await page.keyboard.press("Alt+d");
    assert.deepEqual([await address.inputValue(), await selected()], ["devbox:~/src", "~/src"]);
    assert.doesNotMatch(await host.innerText(), /devbox/, "it's said once");
    // Pressed again, all of it, with the hosts; and then the path again.
    await page.keyboard.press("Alt+d");
    assert.equal(await selected(), "devbox:~/src");
    await offered.getByText("This computer").waitFor();
    await page.keyboard.press("Alt+d");
    assert.equal(await selected(), "~/src");
    await host.click();
    assert.equal(await selected(), "devbox:~/src");
    await offered.getByText("This computer").waitFor();
    await address.click();
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await w.addressed("~/src");
    await address.click();
    assert.equal(await selected(), "~/src");
    await page.keyboard.type("..");
    assert.equal(await address.inputValue(), "devbox:..");
    await page.keyboard.press("Enter");
    await w.addressed("~");
    // After its name, what's typed is a folder there; by itself, that's the
    // host, for another window.
    const rows = () => offered.locator(".text").allInnerTexts();
    await page.keyboard.press("Alt+d");
    await page.keyboard.type("stag");
    await offered.getByText("stag", {exact: true}).waitFor(); // not what "sta" may be
    await page.locator("rag-navbar .group", {hasText: "Go to folder on devbox"}).waitFor();
    assert.deepEqual([await address.inputValue(), await rows()], ["devbox:stag", ["stag"]]);
    await host.click();
    await page.keyboard.type("devbox");
    await page.locator("rag-navbar [aria-selected=true]", {hasText: "devbox"}).waitFor();
    assert.deepEqual(await rows(), ["devbox"]);
    await page.keyboard.press("Enter");
    await w.asks("new:");
    assert.deepEqual(await w.newWindow(), {host: "devbox", to: "devbox"});
    await host.click();
    await page.keyboard.type("devbox:~/src");
    await page.keyboard.press("Enter");
    await w.addressed("~/src");
    // A tab is on the same host; a window, on this machine; a session, in
    // another tab, though nothing's been done in this one.
    await page.keyboard.press("Control+n");
    assert.deepEqual(await w.newWindow(), {host: "."});
    await page.keyboard.press("Control+t");
    await w.labeled(["src - bash", "src - bash"]);
    await w.idle();
    assert.equal(await page.evaluate(() => JSON.parse(sessionStorage.getItem("places") ?? "")[1].to), "devbox");
    await w.run("cd ..; echo kept");
    const left = await w.id();
    await w.menu("Detach session");
    await w.labeled(["src - bash"]);
    assert.ok(sessions(env).some((l) => l.startsWith(left) && /detached/.test(l)));
    // The button says so at once; and when another's gone, as the user's back.
    const count = (text) => page.waitForFunction((text) => (document.querySelector("rag-tabbar .sessions")?.getAttribute("title")?.match(/\d+ detached/)?.[0] ?? "") === text, text);
    await count("1 detached");
    const other = await open(url);
    await other.detach();
    await page.evaluate(() => dispatchEvent(new Event("focus")));
    await count("2 detached");
    const [ended] = sessions(env).filter((l) => /detached/.test(l) && !l.startsWith(left)).map((l) => l.split(" ")[0]);
    execFileSync(build(), ["sessions", "-kill", ended], {env});
    await page.evaluate(() => dispatchEvent(new Event("focus")));
    await count("1 detached");
    await page.keyboard.press("Control+t");
    await w.labeled(["src - bash", "src - bash"]);
    await w.idle();
    const button = page.getByRole("button", {name: "Sessions"});
    await button.click();
    const row = w.sessions.filter({hasText: "just now"});
    await row.hover();
    assert.match(await row.innerText(), /^~\s+just now$/);
    assert.equal(await page.locator("rag-picker.under .group").first().innerText(), "Other sessions on devbox");
    await row.click();
    await w.labeled(["src - bash", "src - bash", "~ - bash"]);
    await w.idle();
    assert.equal(await w.id(), left);
    assert.equal(await w.output(), "kept");
    // The one selected stays so as they're listed again, though another is
    // in the same folder.
    for (const rest of [["src - bash", "~ - bash"], ["~ - bash"]]) {
        await w.tabs.first().click({button: "right"});
        await page.getByRole("menuitem", {name: "Detach session"}).click();
        await w.labeled(rest);
    }
    await button.click();
    await w.sessions.nth(1).waitFor();
    assert.deepEqual(await w.sessions.locator(".text").allInnerTexts(), ["~/src", "~/src"], "their names don't tell them apart");
    await page.keyboard.press("ArrowDown");
    await page.evaluate(async () => {
        const nav = document.querySelector("rag-navbar");
        await nav.places.listSessions();
        await nav.updateComplete;
    });
    assert.equal(await w.sessions.nth(1).getAttribute("aria-selected"), "true");
    await page.keyboard.press("Escape");
    await host.click();
    // The app's own machine, by name.
    await offered.getByText("This computer").click();
    assert.deepEqual(await w.newWindow(), {host: "."});
});

test("a host is shown without its domain, till the address is edited", {skip}, async () => {
    const name = "first.last@devbox.example.com";
    const {url} = await startServer({bin: fakeSSH().bin, args: ["-app", "-ssh", name]});
    const w = await openWindow(url);
    const host = w.page.locator("rag-navbar .host");
    await w.idle();
    assert.equal((await host.innerText()).trim(), "first.last@devbox");
    assert.match(await host.getAttribute("title") ?? "", /^first\.last@devbox\.example\.com\n/);
    await host.click();
    assert.ok((await w.address.inputValue()).startsWith(`${name}:`));
    const short = (/** @type {string} */ to) => w.page.evaluate((to) => {
        const {places} = document.querySelector("rag-navbar");
        return Object.getOwnPropertyDescriptor(Object.getPrototypeOf(places), "shortHost")?.get?.call({host: to});
    }, to);
    for (const [to, want] of [["devbox", "devbox"], ["devbox.corp.example.com", "devbox"], ["me@10.0.0.12", "me@10.0.0.12"], ["::1", "::1"], ["first.last@devbox", "first.last@devbox"]]) assert.equal(await short(to), want);
});

test("a window left with its sessions running, and all of them attached to again", {skip}, async () => {
    const {url, env} = await startApp();
    const w = await openWindow(url);
    const {page} = w;
    const states = () => sessions(env).map((l) => l.split(/ +/)[1]).sort().join();
    await w.idle();
    await page.getByRole("button", {name: "Menu"}).click();
    assert.equal(await page.getByRole("menuitem", {name: "Attach all detached sessions"}).getAttribute("aria-disabled"), "true", "there's none");
    await page.keyboard.press("Escape");
    for (const dir of ["one", "two", "three"]) {
        if (dir !== "one") await page.keyboard.press("Control+t");
        await w.idle();
        await w.run(`mkdir -p ~/${dir}; cd ~/${dir}; echo in ${dir}`);
    }
    await page.keyboard.press("Control+2"); // whichever's in front
    await w.menu("Detach window");
    await w.asks("close");
    assert.equal(states(), "detached,detached,detached");
    await page.close();

    // Another window, which has a shell of its own.
    const again = await openWindow(url);
    await again.idle();
    await again.menu("Attach all detached sessions");
    await again.labeled(["project - bash", "one - bash", "two - bash", "three - bash"]);
    await again.shows(2);
    await again.idle();
    assert.equal(await again.output(), "in one");
    // One that's open isn't among them.
    await again.press("Control+1");
    await again.menu("Detach window");
    await again.asks("close");
    await again.page.close();
    const {HOME, XDG_RUNTIME_DIR} = env;
    const kept = await open(url);

    // The app, told to as it's launched.
    const all = await startApp({env: {HOME, XDG_RUNTIME_DIR}, args: ["-attach", "all"]});
    const c = await windowOf(await open(all.url));
    await c.labeled(["one - bash", "two - bash", "three - bash", "project - bash"]);
    assert.equal(states(), "attached,attached,attached,attached,attached", "with no shell besides");
    // Reloaded, it has the same.
    await c.page.reload();
    await c.labeled(["one - bash", "two - bash", "three - bash", "project - bash"]);
    await c.idle();

    // With none detached, it's a shell; and it may be told of one.
    const none = await startApp({env: {HOME, XDG_RUNTIME_DIR}, args: ["-attach", "all"]});
    const shell = await windowOf(await open(none.url));
    await shell.idle();
    await shell.labeled(["project - bash"]);
    const one = await startApp({env: {HOME, XDG_RUNTIME_DIR}, args: ["-attach", await shell.id()]});
    const same = await windowOf(await open(one.url));
    await same.idle();
    assert.equal(await same.id(), await shell.id());
});

test("a connection that's lost", {skip}, async () => {
    const {bin, fail} = fakeSSH();
    const {url, proc} = await startServer({bin, args: ["-ssh", "devbox"]});
    const w = await openWindow(url, "gnome");
    const {page} = w;
    const host = page.locator("rag-navbar .host");
    assert.equal(await host.innerText(), "devbox");
    assert.equal(await host.locator(".ring").count(), 0);
    await w.run("echo kept");
    const id = await w.id();

    writeFileSync(fail, "");
    execFileSync("pkill", ["-P", String(proc.pid)]);
    await host.locator(".ring").waitFor();
    assert.equal(await host.innerText(), "devbox", "the ring says it");
    await page.waitForFunction(() => /Reconnecting[^]*Connection reset/.test(document.querySelector("rag-navbar .host")?.getAttribute("title") ?? ""));
    await w.front.locator(".info", {hasText: "Connection reset"}).waitFor();
    assert.equal(await page.locator("rag-toast.shown").count(), 0, "nor a note at each try");
    await w.shot("lost");

    rmSync(fail);
    await host.locator(".ring").waitFor({state: "detached", timeout: 20_000});
    await w.idle();
    assert.equal(await w.id(), id);
    assert.equal(await w.output(), "kept");

    // For good, it says so.
    await page.evaluate(() => document.querySelector("rag-console").session.apply({type: "gone", message: "The session has ended."}));
    await host.locator(".symbol-disconnected").waitFor();
    assert.equal(await host.getAttribute("title"), "The session has ended.");
});

test("a WSL distribution and an ssh host of one name are each there", {skip}, async () => {
    const HOME = tempDir("home");
    mkdirSync(join(HOME, ".ssh"));
    writeFileSync(join(HOME, ".ssh", "config"), "Host Debian\n");
    const bin = tempDir("bin");
    writeFileSync(join(bin, "wsl.exe"), `#!/bin/sh\nexec '${build()}' server -mux\n`, {mode: 0o755});
    const w = await openWindow((await startApp({bin, env: {HOME}, args: ["-wsl=Debian"]})).url);
    for (const [by, host] of [["WSL", "."], ["SSH", "Debian"]]) {
        await w.page.keyboard.press("Alt+d");
        await w.page.keyboard.press("Alt+d");
        await w.page.keyboard.type("Debian");
        await w.offered.filter({hasText: "WSL"}).waitFor(); // it's offered in its own window once it's typed
        await w.offered.filter({hasText: `${by}, new window`}).click();
        await w.page.waitForFunction((host) => new URLSearchParams(window.asked.findLast((a) => a.startsWith("new:"))?.slice(4)).get("host") === host, host);
    }
});

test("a new window is on the host that's set, and WSL isn't remote", {skip}, async () => {
    const config = tempDir("config");
    mkdirSync(join(config, "raggedy-console"));
    writeFileSync(join(config, "raggedy-console", "settings.json"), '{"host": "devbox"}');
    const bin = tempDir("bin");
    writeFileSync(join(bin, "wsl.exe"), `#!/bin/sh\nexec '${build()}' server -mux\n`, {mode: 0o755});
    const w = await openWindow((await startApp({bin, env: {XDG_CONFIG_HOME: config}, args: ["-wsl=Debian"]})).url);
    await w.page.keyboard.press("Control+n");
    await w.asks("new:");
    const {host, to} = await w.newWindow();
    assert.deepEqual([host, to], ["devbox", "devbox"]);
    const looks = (/** @type {object} */ place) => w.page.evaluate((place) => {
        const {places} = /** @type {any} */ (document.querySelector("rag-navbar"));
        places.front().place = place;
        return [places.elsewhere, places.remote];
    }, place);
    assert.deepEqual(await looks({host: "", to: "Debian"}), [false, false]);
    assert.deepEqual(await looks({host: "wsl:Ubuntu", to: "Ubuntu"}), [true, false]);
    assert.deepEqual(await looks({host: "devbox", to: "devbox"}), [true, true]);
    assert.deepEqual(await looks({host: "", to: "devbox"}), [true, true]); // as with -ssh
});
