// Windows on other hosts, and sessions left running and attached to again.
import {execFileSync} from "node:child_process";
import {once} from "node:events";
import {rmSync, writeFileSync} from "node:fs";
import {test} from "node:test";
import assert from "node:assert/strict";
import {build, startServer, startApp, open, openWindow, windowOf, sessions, fakeSSH, skip} from "./harness.js";

test("a window on another host", {skip}, async () => {
    const {url, env} = await startServer({env: {PATH: `${fakeSSH().bin}:${process.env.PATH}`}, args: ["web", "-addr", "127.0.0.1:0", "-app", "-ssh", "devbox"]});
    const w = await openWindow(url);
    const {page, address, offered} = w;
    const host = page.getByRole("button", {name: /^Host/});
    const selected = () => address.evaluate((e) => { const i = /** @type {HTMLInputElement} */ (e); return i.value.slice(i.selectionStart ?? 0, i.selectionEnd ?? 0); });
    const asked = async () => Object.fromEntries(new URLSearchParams((await w.asked("new:")).at(-1)?.slice(4)));
    await w.idle();
    await w.run("cd; mkdir src; cd src");
    assert.match(await host.innerText(), /^devbox/);
    await w.at("~/src");
    // From the path, that's selected; from the host, all of it.
    await page.keyboard.press("Alt+d");
    assert.deepEqual([await address.inputValue(), await selected()], ["devbox:~/src", "~/src"]);
    assert.doesNotMatch(await host.innerText(), /devbox/, "it's said once");
    await host.click();
    assert.equal(await selected(), "devbox:~/src");
    await offered.getByText("This computer").waitFor();
    await address.click();
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await w.at("~/src");
    await address.click();
    assert.equal(await selected(), "~/src");
    await page.keyboard.type("..");
    assert.equal(await address.inputValue(), "devbox:..");
    await page.keyboard.press("Enter");
    await w.at("~");
    // After its name, what's typed is a folder there; by itself, that's the
    // host, for another window.
    const rows = () => offered.locator(".text").allInnerTexts();
    await page.keyboard.press("Alt+d");
    await page.keyboard.type("stag");
    await page.locator("rag-nav .group", {hasText: "Go to folder on devbox"}).waitFor();
    assert.deepEqual([await address.inputValue(), await rows()], ["devbox:stag", ["stag"]]);
    await host.click();
    await page.keyboard.type("devbox");
    await page.locator("rag-nav [aria-selected=true]", {hasText: "devbox"}).waitFor();
    assert.deepEqual(await rows(), ["devbox"]);
    await page.keyboard.press("Enter");
    await page.waitForFunction(() => /** @type {any} */ (window).asked.some((/** @type {string} */ a) => a.startsWith("new:")));
    assert.deepEqual(await asked(), {host: "devbox", to: "devbox"});
    await host.click();
    await page.keyboard.type("devbox:~/src");
    await page.keyboard.press("Enter");
    await w.at("~/src");
    // A tab is on the same host; a window, on this machine; a session, in
    // another tab, though nothing's been done in this one.
    await page.keyboard.press("Control+n");
    assert.deepEqual(await asked(), {host: ".", to: ""});
    await page.keyboard.press("Control+t");
    await w.labeled(["src - bash", "src - bash"]);
    await w.idle();
    assert.equal(await page.evaluate(() => JSON.parse(sessionStorage.getItem("places") ?? "")[1].to), "devbox");
    await w.run("cd ..; echo kept");
    const left = await w.id();
    await page.getByRole("button", {name: "Menu"}).click();
    await page.getByRole("menuitem", {name: "Detach session"}).click();
    await w.labeled(["src - bash"]);
    assert.ok(sessions(env).some((l) => l.startsWith(left) && /detached/.test(l)));
    // The button says so at once; and when another's gone, as the user's back.
    const count = (/** @type {string} */ text) => page.waitForFunction((text) => (document.querySelector("rag-tabs .sessions")?.getAttribute("title")?.match(/\d+ detached/)?.[0] ?? "") === text, text);
    await count("1 detached");
    const other = await open(url);
    await other.press("Control+Shift+P");
    await other.page.locator("rag-picker .choice", {hasText: "Detach session"}).click();
    await other.page.getByText("Detached: the session is still running.").waitFor();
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
    assert.match(await row.innerText(), /^~\s+just now\s+Attach$/);
    assert.equal(await page.locator("rag-picker.under .group").first().innerText(), "Detached on devbox");
    await row.click();
    await w.labeled(["src - bash", "src - bash", "~ - bash"]);
    await w.idle();
    assert.equal(await w.id(), left);
    assert.equal(await w.output(), "kept");
    // The one selected stays so as they're listed again, though another is
    // in the same folder.
    await button.click();
    await w.sessions.nth(1).waitFor();
    await page.keyboard.press("ArrowDown");
    await page.evaluate(async () => {
        const nav = /** @type {any} */ (document.querySelector("rag-nav"));
        await nav.places.listSessions();
        await nav.updateComplete;
    });
    assert.equal(await w.sessions.nth(1).getAttribute("aria-selected"), "true");
    await page.keyboard.press("Escape");
    await host.click();
    // The app's own machine, by name.
    await offered.getByText("This computer").click();
    assert.deepEqual(await asked(), {host: ".", to: ""});
    assert.deepEqual(w.errors, []);
});

test("a window left with its sessions running, and all of them attached to again", {skip}, async () => {
    const {url, env} = await startApp();
    const w = await openWindow(url);
    const {page} = w;
    const item = async (/** @type {string} */ name) => {
        await page.getByRole("button", {name: "Menu"}).click();
        return page.getByRole("menuitem", {name});
    };
    const states = () => sessions(env).map((l) => l.split(/ +/)[1]).sort().join();
    await w.idle();
    assert.equal(await (await item("Attach all detached sessions")).getAttribute("aria-disabled"), "true", "there's none");
    await page.keyboard.press("Escape");
    for (const dir of ["one", "two", "three"]) {
        if (dir !== "one") await page.keyboard.press("Control+t");
        await w.idle();
        await w.run(`mkdir -p ~/${dir}; cd ~/${dir}; echo in ${dir}`);
    }
    await page.keyboard.press("Control+2"); // whichever's in front
    await (await item("Detach window")).click();
    await page.waitForFunction(() => /** @type {any} */ (window).asked.includes("close"));
    assert.equal(states(), "detached,detached,detached");
    await page.close();

    // Another window, which has a shell of its own.
    const again = await openWindow(url);
    await again.idle();
    await again.page.getByRole("button", {name: "Menu"}).click();
    await again.page.getByRole("menuitem", {name: "Attach all detached sessions"}).click();
    await again.labeled(["project - bash", "one - bash", "two - bash", "three - bash"]);
    await again.shows(2);
    await again.idle();
    assert.equal(await again.output(), "in one");
    // One that's open isn't among them.
    await again.page.keyboard.press("Control+1");
    await again.page.getByRole("button", {name: "Menu"}).click();
    await again.page.getByRole("menuitem", {name: "Detach window"}).click();
    await again.page.waitForFunction(() => /** @type {any} */ (window).asked.includes("close"));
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
    assert.deepEqual([...w.errors, ...again.errors, ...c.errors, ...kept.errors], []);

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
    const {url, proc} = await startServer({env: {PATH: `${bin}:${process.env.PATH}`}, args: ["web", "-addr", "127.0.0.1:0", "-ssh", "devbox"]});
    const w = await openWindow(url, "gnome");
    const {page} = w;
    const host = page.locator("rag-nav .host");
    assert.equal(await host.innerText(), "devbox");
    assert.equal(await host.locator(".ring").count(), 0);
    await w.run("echo kept");
    const id = await w.id();

    writeFileSync(fail, "");
    execFileSync("pkill", ["-P", String(proc.pid)]);
    await host.locator(".ring").waitFor();
    assert.equal(await host.innerText(), "devbox", "the ring says it");
    await page.waitForFunction(() => /Reconnecting[^]*Connection reset/.test(document.querySelector("rag-nav .host")?.getAttribute("title") ?? ""));
    await w.front.locator(".info", {hasText: "Connection reset"}).waitFor();
    assert.equal(await page.locator("rag-toast.shown").count(), 0, "nor a note at each try");
    if (process.env.SHOTS) await page.screenshot({path: `${process.env.SHOTS}/lost.png`});

    rmSync(fail);
    await host.locator(".ring").waitFor({state: "detached", timeout: 20_000});
    await w.idle();
    assert.equal(await w.id(), id);
    assert.equal(await w.output(), "kept");

    // For good, it says so.
    await page.evaluate(() => document.querySelector("rag-console").session.apply({type: "gone", message: "The session has ended."}));
    await host.locator(".symbol-disconnected").waitFor();
    assert.equal(await host.getAttribute("title"), "The session has ended.");
    assert.deepEqual(w.errors, []);
});
