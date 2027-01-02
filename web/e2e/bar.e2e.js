// The app's window: its bar, and the menus and lists it opens.
import {test} from "node:test";
import assert from "node:assert/strict";
import {build, startApp, open, openWindow, sessions, skip} from "./harness.js";

test("the bar", {skip}, async (t) => {
    const {url, env} = await startApp();
    const w = await openWindow(url);
    const {page, address, offered} = w;
    /** The window menu's items for the folders before and after. */
    const [previous, next] = ["Previous folder", "Next folder"].map((name) => page.getByRole("menuitem", {name}));
    const menu = page.getByRole("button", {name: "Menu"});

    await t.test("goes to the folder typed, completed, with no command", async () => {
        await w.run("mkdir -p src/web src/webber other");
        await w.addressed("~/project");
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
        await w.addressed("~/project/src/web");
        assert.ok(await w.focused());
        assert.equal(await w.front.locator(".command").count(), 1);
        await w.run("pwd");
        assert.match(await w.output(), /\/project\/src\/web$/);
    });

    await t.test("Tab goes in folders, and Shift-Tab out", async () => {
        const has = (/** @type {string} */ value) => page.waitForFunction((value) => /** @type {HTMLInputElement} */ (document.querySelector("rag-navbar input")).value === value, value);
        const press = async (/** @type {string} */ key, /** @type {string} */ value) => {
            await page.keyboard.press(key);
            await has(value);
        };
        await page.keyboard.press("Alt+d");
        await press("Tab", "~/project/src/web/"); // from where it is
        await press("Shift+Tab", "~/project/src/");
        await press("Shift+Tab", "~/project/");
        await page.keyboard.type("src/we");
        await press("Tab", "~/project/src/web");
        await press("Tab", "~/project/src/web/"); // though there's a webber
        await press("Shift+Tab", "~/project/src/");
        await offered.getByText("~/project/src/webber").waitFor();
        await page.keyboard.press("Tab"); // they have "web" in common
        await has("~/project/src/web");
        await press("Shift+Tab", "~/project/src/");
        await press("Shift+Tab", "~/project/");
        await press("Shift+Tab", "~/");
        await page.keyboard.type("proj");
        await press("Tab", "~/project/");
        await page.keyboard.press("Tab"); // with none in common, on to the next
        await page.locator("rag-navbar .offered [aria-selected=true]", {hasText: "~/project/other"}).waitFor();
        await press("Tab", "~/project/other/");
        // A recent one that's selected.
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        await page.keyboard.press("Alt+d");
        await page.keyboard.press("ArrowDown");
        const recent = await page.locator("rag-navbar .offered [aria-selected=true] .text").innerText();
        await press("Tab", `${recent}/`);
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        assert.ok(await w.focused());
        // Escape closes the list for good, though the folders are still to come.
        await page.keyboard.press("Alt+d");
        await page.evaluate(() => {
            const {tab} = /** @type {any} */ (document.querySelector("rag-navbar"));
            tab.folders = async (/** @type {string} */ typed) => {
                await new Promise((done) => setTimeout(done, 200));
                delete tab.folders;
                return tab.folders(typed);
            };
        });
        await page.keyboard.type("s");
        await page.keyboard.press("Escape");
        await page.evaluate(() => /** @type {any} */ (document.querySelector("rag-navbar")).known);
        await page.keyboard.press("Escape");
        assert.ok(await w.focused());
    });

    await t.test("the menu goes back through folders, and forward", async () => {
        await menu.click();
        await previous.click();
        await w.addressed("~/project");
        await menu.click();
        await next.click();
        await w.addressed("~/project/src/web");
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
    const chosen = page.locator("rag-navbar [aria-selected=true]");
    const host = page.getByRole("button", {name: /^Host/});

    await t.test("offers folders commands were run in; Escape leaves it as it was", async () => {
        await page.getByRole("button", {name: "Recent folders"}).click();
        assert.deepEqual(await rows(), ["~/project/src/web", "~/project"]); // the last first, but this one
        assert.equal(await chosen.count(), 0, "nothing's chosen till the user does");
        await page.keyboard.press("ArrowDown");
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        await w.addressed("~");
        assert.ok(await w.focused());
        await page.keyboard.press("Alt+d");
        await page.keyboard.type("no/where");
        await page.keyboard.press("Enter");
        await page.locator("rag-toast.shown", {hasText: "no folder no/where"}).waitFor();
        await w.addressed("~");
    });

    await t.test("says what's typed may be, and Enter does the first", async () => {
        await w.run("mkdir ~/box ~/box/in; cd ~/project");
        await host.click();
        const typed = async (text, want) => {
            await address.fill(text);
            for (let i = 0; i < 50 && String(await rows()) !== String(want); i++) await page.waitForTimeout(50);
            assert.deepEqual(await rows(), want);
            assert.equal(await chosen.locator(".text").innerText(), want[0].split(" | ")[0]);
        };
        await typed("src", ["src", "src | SSH, new window"]); // a folder first, if there's one
        await typed("sr", ["src", "sr | SSH, new window"]);
        await typed("staging", ["staging | SSH, new window"]);
        await typed("src/", ["src/", "src/web", "src/webber"]); // itself, not what's in it
        await typed("staging:", ["staging | SSH, new window"]);
        await typed("me@staging:~/x", ["me@staging:~/x | SSH, new window"]);
        await typed("..", [".."]);
        await typed("we", ["~/project/src/web", "we | SSH, new window"]); // one used lately
        // From the folder, it's one.
        await page.keyboard.press("Alt+d");
        await typed("sr", ["src"]);
        await typed("staging", ["staging"]);
        await typed("staging:", ["staging | SSH, new window"]);
        // One that's gone isn't offered again.
        await w.run("mkdir ~/gone; cd ~/gone; true; cd ~/project");
        await w.run("cd ~/gone");
        await w.run("pwd");
        await w.run("rmdir ~/gone; cd ~/project");
        await page.keyboard.press("Alt+d");
        await typed("gon", ["~/gone"]);
        await page.keyboard.press("Enter");
        await page.locator("rag-toast.shown", {hasText: "no folder ~/gone"}).waitFor();
        await page.keyboard.press("Alt+d");
        await typed("gon", ["gon"]);
        // Nor is one the user takes out, though it's there.
        for (const c of ["cd ~/box", "pwd", "cd ~/box/in", "pwd", "cd ~/project"]) await w.run(c);
        await page.getByRole("button", {name: "Recent folders"}).click();
        const listed = async (/** @type {string[]} */ want) => {
            for (let i = 0; i < 50 && String((await rows()).slice(0, want.length)) !== String(want); i++) await page.waitForTimeout(50);
            assert.deepEqual((await rows()).slice(0, want.length), want);
        };
        await listed(["~/box/in", "~/box", "~/project/src/web"]);
        await page.keyboard.press("ArrowDown");
        await page.keyboard.press("Shift+Delete");
        await listed(["~/box", "~/project/src/web"]);
        assert.equal(await chosen.locator(".text").innerText(), "~/box", "the next is chosen");
        await chosen.getByRole("button", {name: "Remove"}).click();
        await listed(["~/project/src/web"]);
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        // From the host's button, those on any host, before the hosts.
        await page.evaluate(async () => {
            const {useFolder} = await import("/src/app/app.js");
            await useFolder({host: "staging", dir: "/etc/nginx"});
        });
        await page.keyboard.press("Alt+d");
        await page.keyboard.press("Alt+d");
        await offered.getByText("staging:/etc/nginx").waitFor();
        const [first, second] = await rows();
        assert.deepEqual([first, second], ["staging:/etc/nginx | SSH, new window", "~/project/src/web"]);
        assert.ok(!(await rows()).includes("~/project"), "not the one it's in");
        await page.keyboard.press("Escape");
        await page.keyboard.press("Alt+d");
        await typed("ngi", ["ngi"]);
        // However soon Enter comes.
        await page.keyboard.press("Control+a");
        await page.keyboard.type("~/bo");
        await page.keyboard.press("Enter");
        await w.addressed("~/box");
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
        // This window's other tab isn't among them.
        await w.sessions.filter({hasText: "No other sessions"}).waitFor();
        await page.keyboard.press("Escape");
        await page.locator("rag-tabbar .tab", {hasText: "other"}).click({button: "right"});
        await page.getByRole("menuitem", {name: "Detach session"}).click();
        await w.labeled(["~ - bash"]);
        await button.click();
        // What was last known, till the host says.
        await w.sessions.filter({hasText: /other[^]*just now/}).waitFor();
        await button.click(); // which closes it, too
        await w.sessions.first().waitFor({state: "hidden"});
        await page.keyboard.type("x"); // back at the prompt
        await page.keyboard.press("Backspace");
        await button.click();
        await w.sessions.first().waitFor();
        await page.keyboard.press("Enter");
        await w.shows(2);
        await w.addressed("~/project/other");
        assert.ok(await w.focused());
        await w.start("exit");
        await w.labeled(["~ - bash"]);
    });

    await t.test("shows what others are up to, as it changes", async () => {
        await page.keyboard.press("Control+t");
        await w.idle();
        await w.start("sleep 1.5; read -p 'Go on? ' x; false");
        const detach = async () => {
            await page.locator("rag-tabbar .tab.front").click({button: "right"});
            await page.getByRole("menuitem", {name: "Detach session"}).click();
        };
        await detach();
        await w.labeled(["~ - bash"]);
        const button = page.getByRole("button", {name: "Sessions"});
        await button.click();
        await page.locator(".picker.under .state.busy").waitFor();
        await w.sessions.filter({hasText: "Go on?"}).waitFor(); // though nothing has asked again
        await page.locator(".picker.under .state.asking").waitFor();
        await page.getByRole("button", {name: "Sessions, 1 detached, 1 to look at"}).waitFor();
        await page.keyboard.press("Enter");
        await w.shows(2);
        await page.keyboard.type("yes");
        await page.keyboard.press("Enter");
        await w.idle();
        await page.getByRole("button", {name: "Sessions", exact: true}).waitFor();
        // How it ended was seen, before it was left.
        await detach();
        await w.labeled(["~ - bash"]);
        await page.getByRole("button", {name: "Sessions, 1 detached", exact: true}).click();
        await page.keyboard.press("Enter");
        await w.shows(2);
        await w.idle();
        await w.start("exit 0");
        await w.labeled(["~ - bash"]);
    });

    await t.test("a host opens a window there; so does a tab let go of here from another", async () => {
        await page.keyboard.press("Alt+d");
        await page.keyboard.type("me@elsewhere.invalid:~/x");
        await page.keyboard.press("Enter");
        await w.asks("new:");
        assert.deepEqual(await w.newWindow(), {host: "me@elsewhere.invalid", to: "me@elsewhere.invalid", dir: "~/x"});
        await w.tell("take", "host=devbox&to=devbox&session=s");
        assert.deepEqual(await w.newWindow(), {host: "devbox", to: "devbox", session: "s"});
        await w.labeled(["~ - bash"]);
    });

    await t.test("the menu", async () => {
        const list = page.getByRole("menu");
        await menu.click();
        await list.waitFor();
        await page.keyboard.press("n"); // New tab
        await page.keyboard.press("ArrowDown"); // New window
        await page.keyboard.press("Enter");
        assert.deepEqual((await w.newWindow()).dir, await w.front.evaluate((el) => el.session.dir));
        assert.ok(await w.focused());
        await menu.click();
        await page.locator("rag-navbar .more[aria-expanded=true]").waitFor(); // pressed
        await menu.click();
        await page.locator("rag-navbar .more[aria-expanded=false]").waitFor();
        await list.waitFor({state: "hidden"}); // its button closes it
        // So does the window losing the keyboard: to another, or a menu of the system's.
        await menu.click();
        await list.waitFor();
        await page.evaluate(() => void dispatchEvent(new Event("blur")));
        await list.waitFor({state: "hidden"});
        assert.ok(await w.focused());
        // And a right-click elsewhere, which may be for one.
        await menu.click();
        await list.waitFor();
        await page.locator("rag-navbar input").click({button: "right"});
        await list.waitFor({state: "hidden"});
        await page.keyboard.press("Escape"); // the address, which it's in now
    });

    await t.test("Ctrl-Shift-? shows the keyboard shortcuts, and closes them", async () => {
        const sheet = page.getByRole("dialog", {name: "Keyboard Shortcuts"});
        await page.keyboard.press("Control+Shift+?");
        await sheet.getByText("Search history").waitFor();
        // It keeps its shape as it fades.
        const [open, closing] = await sheet.evaluate((el) => {
            const shape = () => [...el.children].map((c) => [c.offsetLeft, c.offsetTop, c.offsetWidth, c.offsetHeight]);
            const open = shape();
            el.close();
            return [open, shape()];
        });
        assert.deepEqual(closing, open);
        await sheet.waitFor({state: "detached"});
        await page.keyboard.press("Control+Shift+?");
        await sheet.waitFor();
        await page.keyboard.press("Control+Shift+?");
        await sheet.waitFor({state: "detached"});
        assert.ok(await w.focused());
        // And plain, at the prompt, comments.
        await page.keyboard.type("true");
        await page.keyboard.press("Control+/");
        assert.equal(await w.prompt.innerText(), "# true");
        await page.keyboard.press("Control+c");
        // While a program is reading keys, too.
        await w.start("read -rsn1 k; echo got $k");
        await page.locator(".raw-input:focus").waitFor();
        await page.keyboard.press("Control+Shift+L"); // Alt-D is the program's
        await page.locator("rag-navbar input:focus").waitFor();
        await page.keyboard.press("Escape");
        await page.keyboard.press("Escape");
        await page.locator(".raw-input:focus").waitFor();
        await page.keyboard.press("Control+Shift+?");
        await sheet.waitFor();
        await page.keyboard.press("Escape");
        await sheet.waitFor({state: "detached"});
        await page.keyboard.press("q");
        await w.last.locator(".line", {hasText: "got q"}).waitFor();
    });

    await t.test("about it, from the menu, says which build it is", async () => {
        const about = page.getByRole("dialog", {name: "About Raggedy Console"});
        await w.menu("About Raggedy Console");
        await about.getByText(/^(Build [0-9a-f]{7}|Development build)/).waitFor();
        assert.equal(await about.evaluate((el) => getComputedStyle(el).userSelect), "none");
        await about.getByRole("link", {name: "Source code"}).click();
        assert.deepEqual(await w.asked("open:"), ["open:https://github.com/subhav/console"], "in the user's browser");
        await page.keyboard.press("Escape");
        await about.waitFor({state: "detached"});
        assert.ok(await w.focused());
    });

    await t.test("the balloon there comes loose, till the next command", async () => {
        await w.menu("About Raggedy Console");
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
        await page.locator("rag-tabbar .tab", {hasText: "left"}).click({button: "right"});
        await page.getByRole("menuitem", {name: "Detach session"}).click();
        await page.getByText("Detached from left: its session is still running").waitFor();
        await w.labeled(["~ - bash"]);
        assert.ok(sessions(env).some((l) => l.startsWith(left) && /detached/.test(l)), "it waits");
    });

    await t.test("the palette does what the menus do, and what can be done now", async () => {
        const rows = page.locator(".picker .choice .text");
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
    });

    await t.test("the browser's own menu is only for where one types", async () => {
        const offered = (at) => page.evaluate((at) => {
            const el = [...document.querySelectorAll(at)].find((el) => el.checkVisibility());
            if (!el) throw new Error(`no ${at}`);
            return el.dispatchEvent(new MouseEvent("contextmenu", {bubbles: true, cancelable: true}));
        }, at);
        for (const at of ["rag-console .cells", "rag-navbar", "rag-tabbar .sessions", "rag-navbar .host", "rag-navbar .more", "rag-tabbar", "rag-tabbar .label"]) assert.equal(await offered(at), false, at);
        for (const at of ["rag-navbar input", "rag-console .cm-content"]) assert.equal(await offered(at), true, at);
        await page.keyboard.press("Escape"); // the tab's own
    });

    await t.test("a console's menu copies what's selected, or else a command", async () => {
        const items = page.locator("rag-menu:popover-open .item");
        const texts = () => page.locator("rag-menu:popover-open .item .text").allInnerTexts();
        await w.run("echo some words; echo more");
        await w.last.locator(".line", {hasText: "some"}).click({button: "right", position: {x: 400, y: 5}});
        assert.deepEqual(await texts(), ["Copy command and output", "Add shortcut…", "Find…"]);
        await items.first().click();
        await page.getByText("Copied the command and its output").waitFor();
        assert.equal((await w.asked("copy:")).at(-1), "copy:$ echo some words; echo more\nsome words\nmore\n");
        const word = {position: {x: 5, y: 5}};
        await w.last.locator(".line", {hasText: "some"}).dblclick(word);
        await w.last.locator(".line", {hasText: "some"}).click({button: "right", ...word});
        assert.deepEqual(await texts(), ["Copy"]);
        await items.first().click();
        assert.equal((await w.asked("copy:")).at(-1)?.trim(), "copy:some");
    });

    await t.test("the window's menu is all in reach, however small that is", async () => {
        const size = page.viewportSize();
        await page.setViewportSize({width: 200, height: 250});
        await page.getByRole("button", {name: "Menu"}).click();
        const {left, bottom} = await page.locator("rag-menu:popover-open").evaluate((menu) => {
            menu.scrollTop = menu.scrollHeight;
            return {left: menu.getBoundingClientRect().left, bottom: menu.querySelector(".item:last-child")?.getBoundingClientRect().bottom};
        });
        assert.ok(left >= 0 && bottom <= 250, `from ${left}, to ${bottom}`);
        await page.keyboard.press("Escape");
        await page.setViewportSize(size);
    });

    await t.test("the new tab button's menu, and the palette, have the host's other shells", async () => {
        // Whichever this computer has: found by their names, though bash is its default.
        // They're asked for as a session is, whether or not it's a new one.
        await page.reload();
        await page.waitForFunction(() => document.querySelector("rag-navbar")?.places.sessions);
        const shells = await page.evaluate(() => document.querySelector("rag-navbar").places.shells);
        assert.ok(!shells.includes("bash"), "that's a new tab's anyway");
        const items = page.getByRole("menuitem");
        await page.locator("rag-tabbar .new").click({button: "right"});
        await items.first().waitFor();
        assert.deepEqual(await page.locator("rag-menu:popover-open .item .text").allInnerTexts(), ["New tab", "New window", ...shells.map((s) => `New tab with ${s}`)]);
        await page.keyboard.press("Escape");
        if (!shells.includes("zsh")) return;
        const kind = (n, shell) => page.locator(`rag-tabbar .tab .label >> nth=${n}`).filter({hasText: new RegExp(`${shell}\\s*$`)}).waitFor();
        await page.locator("rag-tabbar .new").click({button: "right"});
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
    });
});
