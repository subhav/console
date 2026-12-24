// The app's window: its tabs, its bar, and its side panel, as in a window of
// the app's own (console.exe's), whose title bar the page draws.
import {execFileSync} from "node:child_process";
import {existsSync, readFileSync, rmSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {test} from "node:test";
import {once} from "node:events";
import {createServer} from "node:http";
import assert from "node:assert/strict";
import {build, startServer, startApp, open, sessions, fakeSSH, skip} from "./harness.js";

/**
 * Opens the app's window, as console.exe's page, which posts messages to it.
 * @param {string} url
 * @param {"windows" | "gnome" | "mac"} [platform]
 * @param {boolean} [webkit] whether it's in WebKit, whose app shows the
 *     system's menus, not a browser or WebView2, whose page draws its own
 */
async function openWindow(url, platform = "windows", webkit = false) {
    const c = await open(url, {origin: "http://wails.localhost", platform, mac: platform === "mac"});
    await c.page.addInitScript((webkit) => {
        const w = /** @type {any} */ (window);
        w.asked = [];
        const host = {postMessage: (/** @type {string} */ m) => w.asked.push(m)};
        if (webkit) w.webkit = {messageHandlers: {external: host}};
        else w.chrome = {webview: host};
    }, webkit);
    await c.page.reload();
    return windowOf(c);
}

/** @param {import("./harness.js").Console} c */
async function windowOf(c) {
    const {page} = c;
    page.setDefaultTimeout(8000);
    await page.waitForSelector(".tab-page:not(.behind) .current .cm-content");
    const front = page.locator(".tab-page:not(.behind) rag-console");
    const prompt = front.locator(".current .cm-content");
    const w = {
        page, front, prompt, errors: c.errors,
        tabs: page.locator("rag-tabs .tab"),
        address: page.locator("rag-nav input"),
        offered: page.locator("rag-nav .offered [role=option]"),
        sessions: page.locator("rag-picker.under [role=option]"),
        idle: () => page.waitForFunction(() => {
            const s = /** @type {any} */ (document.querySelector(".tab-page:not(.behind) rag-console")).session;
            return s.connected && s.dir && !s.running;
        }),
        /** @param {string} command */
        async run(command, wait = true) {
            await prompt.click();
            await page.keyboard.type(command);
            await page.keyboard.press("Enter");
            if (wait) await w.idle();
        },
        output: () => front.locator(".command").last().locator(".cell.stdout > .body").innerText(),
        /** Waits for a tab to be in front. @param {number} n from 1 */
        shows: (n) => page.locator(`rag-tabs .tab:nth-child(${n})[aria-selected=true]`).waitFor(),
        labels: () => page.locator("rag-tabs .tab .label").allInnerTexts(),
        /** Waits for the tabs' labels. @param {string[]} want */
        async labeled(want) {
            await page.waitForFunction((want) => [...document.querySelectorAll("rag-tabs .tab .label")].map((e) => e.textContent).join() === want, want.join(), {timeout: 5000})
                .catch(async () => assert.deepEqual(await w.labels(), want));
        },
        id: () => front.evaluate((/** @type {any} */ el) => el.session.id),
        /** @param {string} m */
        asked: (m) => page.evaluate((m) => /** @type {any} */ (window).asked.filter((/** @type {string} */ a) => a.startsWith(m)), m),
        focused: () => page.evaluate(() => document.activeElement?.closest(".tab-page:not(.behind) .cell.current") !== null),
        /** The address, as it's shown. @param {string} want */
        async at(want) {
            await page.waitForFunction((want) => /** @type {any} */ (document.querySelector("rag-nav input")).value === want, want, {timeout: 5000})
                .catch(async () => assert.equal(await w.address.inputValue(), want));
        },
    };
    return w;
}

test("tabs", {skip}, async (t) => {
    const {url, env} = await startApp();
    const w = await openWindow(url);
    const {page} = w;
    const press = (/** @type {string} */ k) => page.keyboard.press(k);

    await t.test("a new one is in the same folder, and in front", async () => {
        await w.run("mkdir one two; cd one");
        await w.labeled(["one - bash"]);
        await press("Control+t");
        await w.labeled(["one - bash", "one - bash"]);
        await w.idle();
        assert.ok(await w.focused());
        await w.run("cd ../two; echo hi");
        assert.equal(await w.output(), "hi");
        await w.labeled(["one - bash", "two - bash"]);
        await press("Control+1");
        await w.shows(1);
        assert.ok(await w.focused());
        await page.keyboard.type("x"); // to this one alone
        assert.equal(await w.prompt.innerText(), "x");
        await press("Control+Tab");
        assert.equal((await w.prompt.innerText()).trim(), "");
        await press("Control+Shift+Tab");
        await press("Backspace");
        await page.waitForFunction(() => document.title === "one - bash - Console");
    });

    await t.test("says what a command behind does, and how it ended", async () => {
        await press("Control+2");
        await w.run("sleep 1; false", false);
        await page.locator("rag-tabs .tab:nth-child(2) .state.busy").waitFor();
        await press("Control+1");
        await page.locator("rag-tabs .tab:nth-child(2) .state.failed").waitFor();
        await press("Control+2");
        await page.locator("rag-tabs .state.failed").waitFor({state: "detached"});
    });

    await t.test("a program reading keys keeps a terminal's, but not Ctrl-Tab", async () => {
        await w.run("read -rsn1 k; printf %q \"$k\"", false);
        await page.waitForSelector(".tab-page:not(.behind) .raw-input");
        await press("Control+Tab");
        await w.shows(1);
        await press("Control+Shift+Tab");
        await press("Control+t");
        await w.idle();
        assert.equal(await w.output(), "$'\\024'");
        assert.equal(await w.tabs.count(), 2);
    });

    await t.test("are dragged to reorder them, and out into a window", async () => {
        const box = async (/** @type {number} */ n) => /** @type {{x: number, y: number, width: number}} */ (await w.tabs.nth(n).boundingBox());
        let b = await box(1);
        await page.mouse.move(b.x + 30, b.y + 15);
        await page.mouse.down();
        await page.mouse.move(b.x - b.width + 20, b.y + 15, {steps: 5});
        await page.mouse.up();
        await w.labeled(["two - bash", "one - bash"]);
        const id = await w.id();
        await press("Control+t");
        await w.idle();
        b = await box(0);
        await page.mouse.move(b.x + 30, b.y + 15);
        await page.mouse.down();
        await page.mouse.move(b.x + 60, b.y + 200, {steps: 5});
        await page.mouse.up();
        await w.labeled(["one - bash", "two - bash"]);
        // The window whose tabs are there takes it, or a new one.
        const [, at, place] = /^drop:(-?\d+,-?\d+):(.*)$/.exec((await w.asked("drop:"))[0]) ?? [];
        assert.match(at, /^\d+,\d+$/);
        assert.equal(new URLSearchParams(place).get("session"), id);
        const n = await w.tabs.count();
        await page.evaluate((place) => dispatchEvent(new CustomEvent("take", {detail: place})), place);
        await w.idle();
        assert.equal(await w.id(), id);
        assert.equal(await w.tabs.count(), n + 1);
        await press("Control+w");
        await w.labeled(["one - bash", "two - bash"]);
    });

    await t.test("stay as they were when the page reloads", async () => {
        await w.run("echo kept");
        const id = await w.id();
        await page.reload();
        await w.labeled(["one - bash", "two - bash"]);
        await w.idle();
        assert.equal(await w.id(), id);
        assert.equal(await w.output(), "kept");
        assert.deepEqual((await w.asked("sessions:")).at(-1)?.split(",").length, 2);
    });

    await t.test("one closed can be opened again, with its shell", async () => {
        await press("Control+9");
        await w.run("echo used");
        const id = await w.id();
        await press("Control+w");
        await w.labeled(["one - bash"]);
        assert.ok(await w.focused());
        assert.match(sessions(env).find((s) => s.startsWith(id)) ?? "", /closing/);
        await page.getByRole("button", {name: "Reopen"}).click();
        await w.labeled(["one - bash", "two - bash"]);
        await w.idle();
        assert.equal(await w.id(), id);
        await w.run("exit"); // and one whose shell exits goes
        await w.labeled(["one - bash"]);
        assert.deepEqual(await w.asked("close"), []);
        await press("Control+w");
        assert.deepEqual(await w.asked("close"), ["close"]);
    });

    await t.test("goes to a session: the tab that has it, or the window asked for it", async () => {
        await press("Control+t");
        await w.idle();
        await w.run("cd ../two; echo used");
        await press("Control+Shift+p");
        const row = page.locator("rag-picker .choice", {hasText: "Switch to"});
        await row.click();
        await w.shows(1);
        const id = await page.locator(".tab-page.behind rag-console").evaluate((/** @type {any} */ el) => el.session.id);
        await page.evaluate((id) => dispatchEvent(new CustomEvent("show", {detail: id})), id);
        await w.shows(2);
    });

    await t.test("the title bar's buttons ask the window", async () => {
        await page.getByRole("button", {name: "Minimize"}).click();
        await page.getByRole("button", {name: "Maximize"}).click();
        await page.evaluate(() => dispatchEvent(new CustomEvent("frame", {detail: {maximized: true}})));
        await page.getByRole("button", {name: "Restore"}).waitFor();
        assert.equal((await w.asked("m")).join(), "minimize,maximize");
        assert.deepEqual(w.errors, []);
    });
});

test("a browser's app window has tabs once there are two", {skip}, async () => {
    const {url} = await startApp();
    const w = await windowOf(await open(url));
    assert.equal(await w.page.locator("rag-tabs").isVisible(), false);
    assert.equal(await w.page.locator("rag-status").count(), 0);
    await w.page.keyboard.press("Control+t");
    await w.labeled(["project - bash", "project - bash"]);
    assert.equal(await w.page.locator("rag-tabs").isVisible(), true);
    assert.equal(await w.page.locator(".window-buttons").count(), 0);
    assert.deepEqual(w.errors, []);
});

test("the bar", {skip}, async (t) => {
    const {url, env} = await startApp();
    const w = await openWindow(url);
    const {page, address, offered} = w;
    /** The window menu's items for the folders before and after. */
    const [previous, next] = ["Previous folder", "Next folder"].map((name) => page.getByRole("menuitem", {name}));
    const menu = page.getByRole("button", {name: "Menu"});

    await t.test("goes to the folder typed, completed, with no command", async () => {
        await w.run("mkdir -p src/web src/webber other");
        await w.at("~/project");
        await menu.click();
        assert.equal(await previous.getAttribute("aria-disabled"), "true");
        await page.keyboard.press("Escape");
        await address.click();
        await page.keyboard.type("sr");
        await offered.getByText("src", {exact: true}).waitFor();
        await page.keyboard.press("Tab");
        await offered.getByText("src/webber").waitFor();
        await page.keyboard.press("Tab"); // what they have in common
        assert.equal(await address.inputValue(), "src/web");
        await page.keyboard.press("Enter");
        await w.at("~/project/src/web");
        assert.ok(await w.focused());
        assert.equal(await w.front.locator(".command").count(), 1);
        await w.run("pwd");
        assert.match(await w.output(), /\/project\/src\/web$/);
    });

    await t.test("the menu goes back through folders, and forward", async () => {
        await menu.click();
        await previous.click();
        await w.at("~/project");
        await menu.click();
        await next.click();
        await w.at("~/project/src/web");
        await menu.click();
        assert.equal(await next.getAttribute("aria-disabled"), "true");
        await page.keyboard.press("Escape");
        assert.ok(await w.focused());
        await w.run("cd ~");
    });

    await t.test("finds", async () => {
        await page.getByRole("button", {name: "Find", exact: true}).click();
        await w.front.locator(".find input").waitFor();
        await page.keyboard.press("Escape");
    });

    /** The list's rows, each with what's beside it. */
    const rows = () => offered.evaluateAll((els) => els.map((el) => [...el.querySelectorAll(".text, .detail")].map((s) => s.textContent).join(" | ")));
    const chosen = page.locator("rag-nav [aria-selected=true]");
    const host = page.getByRole("button", {name: /^Host/});

    await t.test("offers folders the shell has been in; Escape leaves it as it was", async () => {
        await page.getByRole("button", {name: "Recent folders"}).click();
        assert.deepEqual((await rows()).slice(0, 2), ["~/project/src/web", "~/project"]);
        assert.equal(await chosen.count(), 0, "nothing's chosen till the user does");
        await page.keyboard.press("ArrowDown");
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        await w.at("~");
        assert.ok(await w.focused());
        await page.keyboard.press("Alt+d");
        await page.keyboard.type("no/where");
        await page.keyboard.press("Enter");
        await page.locator("rag-toast.shown", {hasText: "no folder no/where"}).waitFor();
        await w.at("~");
    });

    await t.test("says what's typed may be, and Enter does the first", async () => {
        await w.run("mkdir ~/box ~/box/in; cd ~/project");
        await host.click();
        const typed = async (/** @type {string} */ text, /** @type {string[]} */ want) => {
            await address.fill(text);
            for (let i = 0; i < 50 && String(await rows()) !== String(want); i++) await page.waitForTimeout(50);
            assert.deepEqual(await rows(), want);
            assert.equal(await chosen.locator(".text").innerText(), want[0].split(" | ")[0]);
        };
        await typed("src", ["src", "src | new window"]); // a folder first, if there's one
        await typed("sr", ["src", "sr | new window"]);
        await typed("staging", ["staging | new window"]);
        await typed("src/", ["src/", "src/web", "src/webber"]); // itself, not what's in it
        await typed("staging:", ["staging | new window"]);
        await typed("me@staging:~/x", ["me@staging:~/x | new window"]);
        await typed("..", [".."]);
        // From the folder, it's one.
        await page.keyboard.press("Alt+d");
        await typed("sr", ["src"]);
        await typed("staging", ["staging"]);
        await typed("staging:", ["staging | new window"]);
        // However soon Enter comes.
        await page.keyboard.press("Control+a");
        await page.keyboard.type("~/bo");
        await page.keyboard.press("Enter");
        await w.at("~/box");
        assert.ok(await w.focused());
        await w.run("cd ~");
    });

    await t.test("lists other sessions, and goes to one", async () => {
        await page.keyboard.press("Control+t");
        await w.idle();
        await w.run("cd ~/project/other");
        await page.keyboard.press("Control+1");
        const button = page.getByRole("button", {name: "Sessions"});
        await button.click();
        // What was last known, till the host says.
        await w.sessions.filter({hasText: /other[^]*Switch to/}).waitFor();
        assert.equal(await page.locator("rag-picker.under .group").innerText(), "In this window");
        await button.click(); // which closes it, too
        await w.sessions.first().waitFor({state: "hidden"});
        await page.keyboard.type("x"); // back at the prompt
        await page.keyboard.press("Backspace");
        await button.click();
        await w.sessions.first().waitFor();
        await page.keyboard.press("Enter");
        await w.shows(2);
        await w.at("~/project/other");
        assert.ok(await w.focused());
        await w.run("exit", false);
        await w.labeled(["~ - bash"]);
    });

    await t.test("a host opens a window there; so does a tab let go of here from another", async () => {
        await page.keyboard.press("Alt+d");
        await page.keyboard.type("me@elsewhere.invalid:~/x");
        await page.keyboard.press("Enter");
        await page.waitForFunction(() => /** @type {any} */ (window).asked.some((/** @type {string} */ a) => a.startsWith("new:")));
        const place = {host: "me@elsewhere.invalid", to: "me@elsewhere.invalid", dir: "~/x"};
        const asked = async () => Object.fromEntries(new URLSearchParams((await w.asked("new:")).at(-1)?.slice(4)));
        assert.deepEqual(await asked(), place);
        await page.evaluate(() => dispatchEvent(new CustomEvent("take", {detail: "host=devbox&to=devbox&session=s"})));
        assert.deepEqual(await asked(), {host: "devbox", to: "devbox", session: "s"});
        await w.labeled(["~ - bash"]);
    });

    await t.test("the menu", async () => {
        const menu = page.getByRole("menu");
        await page.getByRole("button", {name: "Menu"}).click();
        await menu.waitFor();
        await page.keyboard.press("n"); // New tab
        await page.keyboard.press("ArrowDown"); // New window
        await page.keyboard.press("Enter");
        assert.deepEqual(Object.fromEntries(new URLSearchParams((await w.asked("new:")).at(-1)?.slice(4))).dir, await w.front.evaluate((/** @type {any} */ el) => el.session.dir));
        assert.ok(await w.focused());
        const button = page.getByRole("button", {name: "Menu"});
        await button.click();
        await page.locator("rag-nav .more[aria-expanded=true]").waitFor(); // pressed
        await button.click();
        await page.locator("rag-nav .more[aria-expanded=false]").waitFor();
        assert.equal(await menu.count(), 0, "its button closes it");
    });

    await t.test("about it, from the menu, says which build it is", async () => {
        const about = page.getByRole("dialog", {name: "About Raggedy Console"});
        await page.getByRole("button", {name: "Menu"}).click();
        await page.getByRole("menuitem", {name: "About Raggedy Console"}).click();
        await about.getByText(/^(Build [0-9a-f]{7}|Development build)/).waitFor();
        assert.equal(await about.evaluate((el) => getComputedStyle(el).userSelect), "none");
        await about.getByRole("link", {name: "Source code"}).click();
        assert.deepEqual(await w.asked("open:"), ["open:https://github.com/subhav/console"], "in the user's browser");
        await page.keyboard.press("Escape");
        await about.waitFor({state: "detached"});
        assert.ok(await w.focused());
    });

    await t.test("the balloon there comes loose, till the next command", async () => {
        await page.getByRole("button", {name: "Menu"}).click();
        await page.getByRole("menuitem", {name: "About Raggedy Console"}).click();
        await page.locator(".about .logo").click();
        await page.locator(".about").waitFor({state: "detached"});
        const balloon = page.locator(".balloon");
        await balloon.waitFor();
        await page.keyboard.type("true"); // the focus is back at the prompt
        assert.equal(await page.locator(".balloon.off").count(), 0);
        await page.keyboard.press("Enter");
        await balloon.waitFor({state: "detached"});
    });

    await t.test("a tab's own menu detaches from it, in front or not", async () => {
        await page.keyboard.press("Control+t");
        await w.idle();
        await w.run("mkdir -p ~/left; cd ~/left");
        const left = await w.id();
        await page.keyboard.press("Control+1");
        await page.locator("rag-tabs .tab", {hasText: "left"}).click({button: "right"});
        await page.getByRole("menuitem", {name: "Detach session"}).click();
        await page.getByText("Detached from left: its session is still running").waitFor();
        await w.labeled(["~ - bash"]);
        assert.ok(sessions(env).some((l) => l.startsWith(left) && /detached/.test(l)), "it waits");
    });

    await t.test("the palette does what the menus do, and what can be done now", async () => {
        const rows = page.locator("rag-picker .choice .text");
        await page.keyboard.press("Control+Shift+P");
        await rows.first().waitFor();
        const all = await rows.allInnerTexts();
        assert.deepEqual(all.slice(0, 5), ["New tab", "New window", "Detach session", "Detach window", "Attach all detached sessions"]);
        assert.ok(!all.includes("Next tab") && !all.includes("Stop the running command"), "there's one tab, and nothing runs");
        await page.keyboard.type("show var");
        await page.keyboard.press("Enter");
        await page.locator("rag-variables").waitFor();
        await page.keyboard.press("Control+Shift+P");
        await page.keyboard.type("hide var");
        await page.keyboard.press("Enter");
        await page.locator("rag-variables").waitFor({state: "detached"});
        assert.deepEqual(w.errors, []);
    });

    await t.test("the browser's own menu is for text, not the window's parts", async () => {
        const offered = (/** @type {string} */ at) => page.evaluate((at) => {
            const el = [...document.querySelectorAll(at)].find((el) => el.checkVisibility());
            if (!el) throw new Error(`no ${at}`);
            return el.dispatchEvent(new MouseEvent("contextmenu", {bubbles: true, cancelable: true}));
        }, at);
        for (const at of ["rag-nav", "rag-tabs .sessions", "rag-nav .host", "rag-nav .more", "rag-tabs", "rag-tabs .label"]) assert.equal(await offered(at), false, at);
        for (const at of ["rag-nav input", "rag-console .cells", "rag-console .cm-content"]) assert.equal(await offered(at), true, at);
        await page.keyboard.press("Escape"); // the tab's own
    });

    await t.test("the new tab button's menu, and the palette, have the host's other shells", async () => {
        // Whichever this computer has: found by their names, though bash is its default.
        // They're asked for as a session is, whether or not it's a new one.
        await page.reload();
        await page.waitForFunction(() => /** @type {any} */ (document.querySelector("rag-nav"))?.places.sessions);
        /** @type {string[]} */
        const shells = await page.evaluate(() => /** @type {any} */ (document.querySelector("rag-nav")).places.shells);
        assert.ok(!shells.includes("bash"), "that's a new tab's anyway");
        const items = page.getByRole("menuitem");
        await page.locator("rag-tabs .new").click({button: "right"});
        await items.first().waitFor();
        assert.deepEqual(await page.locator("rag-menu:popover-open .item .text").allInnerTexts(), ["New tab", "New window", ...shells.map((s) => `New tab with ${s}`)]);
        await page.keyboard.press("Escape");
        if (!shells.includes("zsh")) return;
        const kind = (/** @type {number} */ n, /** @type {string} */ shell) => page.locator(`rag-tabs .tab .label >> nth=${n}`).filter({hasText: new RegExp(`${shell}\\s*$`)}).waitFor();
        await page.locator("rag-tabs .new").click({button: "right"});
        await items.filter({hasText: "zsh"}).click();
        await w.shows(2);
        await w.idle();
        await kind(1, "zsh");
        await page.keyboard.press("Control+t");
        await w.shows(3);
        await w.idle();
        await kind(2, "bash"); // the usual, beside one with another
        await page.keyboard.press("Control+w");
        await page.keyboard.press("Control+Shift+P");
        await page.keyboard.type("tab with zsh");
        await page.keyboard.press("Enter");
        await w.shows(3);
        await w.idle();
        await kind(2, "zsh");
        assert.deepEqual(w.errors, []);
    });
});

test("a pinch sizes the consoles' text, and nothing else", {skip}, async () => {
    const {url} = await startServer();
    const w = await openWindow(url);
    const {page} = w;
    await w.run("seq 1 500");
    const look = () => page.evaluate(() => {
        const cells = /** @type {HTMLElement} */ (document.querySelector("rag-console .cells"));
        return {
            text: getComputedStyle(/** @type {Element} */ (document.querySelector(".cell.stdout"))).fontSize,
            tabs: /** @type {Element} */ (document.querySelector("rag-tabs")).getBoundingClientRect().height,
            scale: visualViewport?.scale,
            end: cells.scrollHeight - cells.scrollTop - cells.clientHeight,
        };
    });
    const before = await look();
    // As a browser says a pinch: many small ones, with Ctrl.
    const pinch = (/** @type {number} */ deltaY) => page.evaluate((deltaY) => {
        const clientY = innerHeight / 2;
        const e = new WheelEvent("wheel", {deltaY, clientY, ctrlKey: true, bubbles: true, cancelable: true});
        for (let i = 0; i < 10; i++) document.querySelector(".cells")?.dispatchEvent(i ? new WheelEvent("wheel", e) : e);
        return e.defaultPrevented;
    }, deltaY);
    const cols = async () => {
        await w.run("tput cols 2>/dev/tty");
        return Number(await w.output());
    };
    const wide = await cols();
    assert.ok(await pinch(-4), "the browser doesn't magnify the page");
    // It's magnified till it's laid out.
    const scale = () => page.locator("rag-console .cells").evaluate((el) => new DOMMatrix(getComputedStyle(el).transform).a);
    assert.ok(Math.abs(await scale() - 1.49) < 0.01, String(await scale()));
    assert.equal((await look()).text, before.text);
    await page.waitForFunction(() => getComputedStyle(/** @type {Element} */ (document.querySelector(".cell.stdout"))).fontSize === "19px");
    await page.waitForTimeout(200);
    assert.equal(await scale(), 1);
    assert.equal(await page.locator(".cell.input > .gutter svg").first().evaluate((el) => el.getBoundingClientRect().width), 15, "the icons are as much larger");
    const after = await look();
    assert.deepEqual([after.tabs, after.scale], [before.tabs, before.scale]);
    assert.ok(Math.abs(after.end - before.end) < 2, `the end stays in view: ${after.end}, from ${before.end}`);
    assert.ok(await cols() < wide * 0.75, "programs are told how much fits");
    // Scrolled up, what's in the middle stays there.
    await w.run("seq 1 3000");
    await page.locator(".cells").hover();
    await page.mouse.wheel(0, -20000);
    await page.waitForTimeout(500);
    const middle = () => page.evaluate(() => {
        const r = /** @type {Element} */ (document.querySelector(".cells")).getBoundingClientRect();
        return Number(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)?.textContent);
    });
    const line = await middle();
    assert.ok(line > 1 && line < 2900, String(line));
    await pinch(4);
    await page.waitForTimeout(500);
    assert.ok(Math.abs(await middle() - line) <= 1, `line ${await middle()} is where ${line} was`);
    await pinch(-4);
    await page.waitForTimeout(300);
    await page.reload();
    await page.waitForFunction(() => document.documentElement.style.getPropertyValue("--mono-size") === "19px");
    assert.deepEqual((await w.asked("text:")).at(-1), "text:19");
    await w.prompt.click();
    await page.keyboard.press("Control+0");
    assert.equal((await look()).text, before.text);
    assert.deepEqual(w.errors, []);
});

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

test("a middle click closes a tab, and pastes nothing", {skip}, async () => {
    const {url} = await startServer();
    const w = await openWindow(url);
    const {page} = w;
    const tabs = page.locator("rag-tabs .tab");
    // Selected, it's what Linux pastes.
    await w.run("echo selected");
    await w.front.getByText("selected", {exact: true}).last().dblclick();
    await page.keyboard.press("Control+t");
    await tabs.nth(1).waitFor();
    await w.idle();
    await page.evaluate(() => addEventListener("paste", () => document.body.dataset.pasted = "", true));
    await tabs.nth(1).click({button: "middle"});
    await tabs.nth(1).waitFor({state: "detached"});
    await page.waitForTimeout(300);
    assert.equal(await page.locator("body[data-pasted]").count(), 0);
    assert.deepEqual(w.errors, []);
});

test("the side panel", {skip}, async (t) => {
    // A server with no desktop, so that files show here.
    const {url} = await startServer({env: {DISPLAY: "", WAYLAND_DISPLAY: "", WSL_DISTRO_NAME: ""}});
    const w = await openWindow(url);
    const {page} = w;
    const panel = page.locator("rag-panel");

    await t.test("shows a file, at its line, in its colors", async () => {
        await w.run("printf 'package main\\n\\nfunc main() {\\n}\\n' > main.go; echo main.go:3:1: oops");
        await w.front.locator("a.link.file").click();
        await panel.locator(".cm-activeLine", {hasText: "func main() {"}).waitFor();
        await panel.locator(".tok-keyword").first().waitFor();
        assert.equal(await panel.locator("h2").innerText(), "main.go");
        await panel.locator(".cm-content").click();
        await page.keyboard.type("no"); // it's to read
        assert.equal(await panel.locator(".cm-line").first().innerText(), "package main");
        await page.keyboard.press("Escape");
        assert.equal(await panel.count(), 0);
        assert.ok(await w.focused());
    });

    await t.test("a file's link has a menu, unless it's selected to copy", async () => {
        const link = w.front.locator("a.link.file");
        const items = () => page.locator("rag-menu:popover-open .item .text").allInnerTexts();
        await link.click({button: "right"});
        assert.deepEqual(await items(), ["Open in side panel", "Copy path"]);
        await page.getByRole("menuitem", {name: "Open in side panel"}).click();
        await panel.locator(".cm-activeLine", {hasText: "func main() {"}).waitFor();
        await page.getByRole("button", {name: "Close panel"}).click();

        await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
        await link.click({button: "right"});
        await page.getByRole("menuitem", {name: "Copy path"}).click();
        await page.waitForFunction(async () => /^\/.*\/main\.go$/.test(await navigator.clipboard.readText()), undefined, {timeout: 5000});

        /** Whether the browser's menu would open. */
        const browsers = () => link.evaluate((el) => el.dispatchEvent(new MouseEvent("contextmenu", {bubbles: true, cancelable: true})));
        await link.evaluate((el) => getSelection()?.selectAllChildren(el));
        assert.equal(await browsers(), true);
        await page.evaluate(() => getSelection()?.removeAllRanges());
        assert.equal(await browsers(), false);
        await page.keyboard.press("Escape");
    });

    await t.test("shows the shell's variables, and what a command changed", async () => {
        await w.run("a=1; b=2");
        await page.getByRole("button", {name: "Menu"}).click();
        await page.getByRole("menuitem", {name: "Show variables"}).click();
        const names = panel.locator("dl").first().locator("dt");
        await names.first().waitFor();
        assert.deepEqual(await names.allInnerTexts(), ["a", "b"]);
        await w.run("a=3");
        await panel.locator(".changed", {hasText: "a"}).first().waitFor();
        assert.deepEqual(await panel.locator("dl").first().locator(".changed").allInnerTexts().then((t) => t.map((s) => s.replace(/\s+/, "="))), ["a=3"]);
        await panel.getByPlaceholder("Filter").fill("HOME=");
        assert.equal(await panel.locator(".variable dt", {hasText: /^HOME$/}).count(), 1);
    });

    const box = async () => /** @type {{x: number, y: number, width: number, height: number}} */ (await panel.boundingBox());
    /** Drags from a place to another. @param {number[]} from @param {number[]} to */
    const drag = async ([x, y], [toX, toY]) => {
        await page.mouse.move(x, y);
        await page.mouse.down();
        await page.mouse.move(toX, toY, {steps: 4});
        await page.mouse.up();
    };

    await t.test("has files beside the variables, a tab each", async () => {
        await w.front.locator("a.link.file").first().click();
        const tabs = panel.getByRole("tab");
        await tabs.nth(1).waitFor();
        assert.deepEqual(await tabs.allInnerTexts(), ["Variables", "main.go"]);
        assert.equal(await panel.locator("rag-variables").isVisible(), false);
        await tabs.nth(0).click();
        assert.equal(await panel.locator("rag-variables").isVisible(), true);
        await w.front.locator("a.link.file").first().click(); // the same again
        assert.equal(await tabs.count(), 2);
        await page.getByRole("button", {name: "Close panel"}).click();
        assert.equal(await panel.locator("h2").innerText(), "Variables");
    });

    await t.test("is sized by its edge, which holds", async () => {
        const before = await box();
        await drag([before.x, 200], [before.x + 50, 200]);
        assert.equal((await box()).width, before.width - 50);
        assert.equal(await page.evaluate(() => localStorage.getItem("panel-width")), String(before.width - 50));
        await page.mouse.dblclick((await box()).x, 200);
        assert.equal((await box()).width, 380);
    });

    await t.test("is dragged to another side, or sent there by its menu", async () => {
        const right = await box();
        await drag([right.x + 60, right.y + 15], [400, 490]);
        const bottom = await box();
        assert.equal(bottom.width, 800);
        assert.equal(bottom.y + bottom.height, 500);
        await drag([300, bottom.y], [300, bottom.y - 30]);
        assert.equal((await box()).height, bottom.height + 30);
        await page.getByRole("button", {name: "Dock side"}).click();
        assert.equal(await page.getByRole("menuitemradio", {checked: true}).innerText(), "Dock at the bottom");
        await page.getByText("Dock left").click();
        assert.deepEqual([(await box()).x, (await box()).width], [0, 380]);
    });

    await t.test("is over the console in a narrow window, and shut by its edge", async () => {
        await page.setViewportSize({width: 420, height: 500});
        await page.waitForSelector("rag-panel.over");
        assert.equal((await box()).width, 380);
        await page.setViewportSize({width: 800, height: 500});
        await page.waitForSelector("rag-panel:not(.over)");
        const {width} = await box();
        await drag([width, 200], [60, 200]);
        assert.equal(await panel.count(), 0);
        assert.deepEqual(w.errors, []);
    });
});

test("a tab behind another stays where it's scrolled to", {skip}, async () => {
    const {url} = await startApp();
    const w = await openWindow(url);
    const {page} = w;
    /** How far the view is from its top, and from its end. */
    const at = () => w.front.locator(".cells").evaluate((e) => [e.scrollTop, e.scrollHeight - e.scrollTop - e.clientHeight].map(Math.round));
    await page.keyboard.press("Control+t");
    await w.shows(2);
    await w.idle();
    // At the end, which moves on while it's behind.
    await w.run("sleep 0.5; seq 100; seq 100", false);
    await page.keyboard.press("Control+1");
    await w.shows(1);
    await page.waitForFunction(() => /** @type {any} */ ([...document.querySelectorAll("rag-console")].at(-1)).session.commandList.at(-1)?.done);
    await page.keyboard.press("Control+2");
    await w.shows(2);
    await page.waitForFunction(() => {
        const e = /** @type {Element} */ (document.querySelector(".tab-page:not(.behind) .cells"));
        return e.scrollTop > 0 && e.scrollHeight - e.scrollTop - e.clientHeight < 4;
    });
    // Scrolled up, where it stays.
    await page.mouse.move(400, 300);
    await page.mouse.wheel(0, -300);
    await page.waitForTimeout(300);
    const [top, below] = await at();
    assert.ok(below > 100);
    await page.keyboard.press("Control+1");
    await w.shows(1);
    await page.keyboard.press("Control+2");
    await w.shows(2);
    await page.waitForTimeout(100);
    assert.deepEqual(await at(), [top, below]);
    assert.deepEqual(w.errors, []);
});

test("the tab in front has the pointer, though others come after it", {skip}, async () => {
    const {url} = await startApp();
    const w = await openWindow(url);
    const {page} = w;
    const below = () => w.front.locator(".cells").evaluate((e) => Math.round(e.scrollHeight - e.scrollTop - e.clientHeight));
    await w.idle();
    await w.run("seq 200");
    await page.keyboard.press("Control+t");
    await w.shows(2);
    await w.idle();
    await page.keyboard.press("Control+1");
    await w.shows(1);
    await page.mouse.move(400, 200);
    await page.mouse.wheel(0, -300);
    await page.waitForTimeout(300);
    assert.ok(await below() >= 300, `${await below()} px from the end`);
    // So has its scrollbar, but for the window's edge, to size it by.
    assert.ok(await w.front.locator(".cells").evaluate((e) => {
        const {right, top} = e.getBoundingClientRect();
        return e.contains(document.elementFromPoint(right - 8, top + 150));
    }));
    assert.deepEqual(w.errors, []);
});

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
