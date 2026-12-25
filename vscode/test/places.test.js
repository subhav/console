// Consoles' places: the panel, editor tabs and windows; and what they open
// in VS Code.
import {test, after} from "node:test";
import assert from "node:assert/strict";
import {launch, sessions as list, setUp, skip, until} from "./harness.js";

/** @param {import("./harness.js").Console} c */
const commands = (c) => c.eval((el) => el.session.commandList.map((/** @type {any} */ x) => x.input));

test("what consoles open", {skip}, async (t) => {
    const at = setUp();
    const c = await launch(at);
    after(() => c.close());
    // What VS Code opens in the browser, it says instead.
    const opened = () => c.app.evaluate(({shell}) => {
        const g = /** @type {any} */ (globalThis);
        if (!g.opened) {
            g.opened = [];
            shell.openExternal = async (url) => void g.opened.push(url);
        }
        return g.opened;
    });
    await opened();
    const p = await c.panel();

    await t.test("a file, at its line", async () => {
        await p.run("grep -n three -r .");
        await p.frame.locator("a.link.file").first().click();
        await until("open", () => c.tabs(), (all) => all.join() === "main.py*");
        await until("at the line", () => c.page.locator(".statusbar").innerText(), (s) => s.includes("Ln 3, Col 1"));
    });

    await t.test("a folder, in the Explorer", async () => {
        await p.run("ls --hyperlink=always");
        await p.frame.locator("a.link.file", {hasText: "src"}).last().click();
        await until("selected", () => c.page.locator(".explorer-viewlet .monaco-list-row.selected, .explorer-viewlet .monaco-list-row.focused").allInnerTexts(), (r) => r.includes("src"));
    });

    await t.test("a web page, in the browser", async () => {
        await p.run("echo https://example.com/x");
        await p.frame.locator("a.link.web").last().click();
        await until("opened", opened, (all) => all.join() === "https://example.com/x");
        await p.run("$BROWSER https://example.com/y");
        // A program asked, not the user: VS Code asks them.
        await c.page.locator(".monaco-dialog-box", {hasText: "example.com/y"}).waitFor();
        await p.press("Escape");
    });

    await t.test("a folder, from the Explorer, in a console", async () => {
        await c.page.locator(".explorer-viewlet .monaco-list-row", {hasText: "src"}).first().click({button: "right"});
        const item = c.page.locator(".monaco-menu .action-label", {hasText: "Open in Console"});
        await until("there", async () => {
            // Again, if the menu didn't take it, and stays.
            if (await item.isVisible()) await item.click();
            return c.tabs();
        }, (all) => all.some((name) => name.startsWith("src - ")));
    });

    await t.test("follows the theme", async () => {
        const look = () => p.frame.evaluate(() => [getComputedStyle(document.documentElement).colorScheme, /** @type {any} */ (document.querySelector("rag-console")).session.colors.bg].join());
        c.set({"workbench.colorTheme": "Default Light Modern"});
        await until("light", look, (l) => l === "light,#f8f8f8");
        c.set({"workbench.colorTheme": "Default High Contrast"});
        await until("dark", look, (l) => l === "dark,#000000");
    });

    await t.test("says what's wrong without its server", async () => {
        c.set({"raggedyConsole.server": "/nope/console"});
        await p.prompt.click();
        // Again, if VS Code hadn't read the setting yet.
        await until("said", async () => {
            await c.command("Console: Start a New Shell");
            await c.page.waitForTimeout(500);
            // In a new page: a new shell's.
            const said = await Promise.all(c.page.frames().map((f) => f.locator("rag-console").allInnerTexts().catch(() => [])));
            return said.flat().join("\n");
        }, (s) => s.includes("no console at /nope/console"));
    });
});

test("where consoles are", {skip}, async (t) => {
    const at = setUp();
    let c = await launch(at);
    after(() => c.close());
    let p = await c.panel();
    /** The editor tab's console. */
    const editor = async () => {
        for (const x of await c.consoles(2)) {
            if (!await x.frame.evaluate(() => document.documentElement.classList.contains("panel"))) return x;
        }
        throw new Error("no console in an editor tab");
    };

    await t.test("an editor tab, named for what runs", async () => {
        await p.run("cd src");
        await c.command("Console: New Console in Editor Area");
        await until("where the last was", () => c.tabs(), (all) => all[0]?.startsWith("src - "));
        const e = await editor();
        await until("focused", () => e.focused());
        await e.run("cd ..; sleep 2", {wait: false});
        await until("named", () => c.tabs(), (all) => all[0] === "src - sleep*");
        await e.idle();
    });

    await t.test("each prompt has its shell's state, but what VS Code shows, unless the setting says", async () => {
        const e = await editor();
        await e.run("mkdir .git; echo 'ref: refs/heads/main' > .git/HEAD; export CONDA_DEFAULT_ENV=ml");
        await p.run("export VIRTUAL_ENV=$HOME/app/.venv");
        await until("conda's", () => e.state(), (s) => s.join() === "ml");
        await until("the venv", () => p.state(), (s) => s.join() === "app");
        c.set({"raggedyConsole.prompt": ["git"]});
        await until("the branch", () => e.state(), (s) => s.join() === "main");
        c.set({"raggedyConsole.prompt": []});
        await until("nothing", () => e.state(), (s) => !s.length);
        await e.run("rm -r .git; unset CONDA_DEFAULT_ENV");
        await p.run("unset VIRTUAL_ENV");
    });

    await t.test("goes on while hidden", async () => {
        const e = await editor();
        await e.run("sleep 1; echo done", {wait: false});
        await c.page.keyboard.press("Control+n");
        await until("hidden", () => c.tabs(), (all) => all.length === 2);
        await e.idle();
        assert.equal(await e.lastOutput(), "done");
        await c.page.keyboard.press("Control+w");
        await until("closed", () => c.tabs(), (all) => all.join() === "project - bash*");
    });

    await t.test("comes back as the window reloads, leaving the focus be", async () => {
        await p.run("echo panel");
        const before = await commands(p);
        await c.page.keyboard.press("Control+p");
        await c.page.locator(".quick-input-widget input[type=text]").fill("main.py");
        await c.page.locator(".quick-input-list .monaco-list-row", {hasText: "main.py"}).first().waitFor();
        await c.page.keyboard.press("Enter");
        await until("open", () => c.tabs(), (all) => all.includes("main.py*"));
        const loaded = c.page.waitForEvent("load");
        await c.command("Developer: Reload Window", {stays: true});
        await loaded;
        p = (await c.consoles(1))[0]; // the other's tab is hidden: not loaded till it's shown
        assert.deepEqual(await commands(p), before);
        assert.ok(!await p.focused());
    });

    await t.test("goes to a window of its own, with its session", async () => {
        await c.page.locator(".tab", {hasText: " - "}).click();
        const before = await commands(await editor());
        const window = c.app.waitForEvent("window");
        await c.command("View: Move Editor into New Window");
        const w = await window;
        const [m] = await c.consoles(1, w);
        assert.deepEqual(await commands(m), before);
        await m.run("echo moved");
    });

    await t.test("comes back as VS Code starts again", async () => {
        await c.close();
        c = await launch(at);
        const all = await until("both", async () => {
            const found = [];
            for (const w of c.app.windows()) {
                for (const f of w.frames()) {
                    if (await f.locator("rag-console .current").count()) found.push((await f.locator("rag-console").evaluate((/** @type {any} */ el) => el.session.commandList.at(-1)?.input)) ?? "");
                }
            }
            return found.sort();
        }, (f) => f.length === 2 && f.every(Boolean));
        assert.deepEqual(all, ["echo moved", "echo panel"]);
    });

    await t.test("closes as its shell exits, and starts another", async () => {
        const panel = (await c.consoles(1))[0];
        await panel.prompt.click();
        await panel.press("Control+d");
        await until("closed", () => c.shows("panel"), (v) => !v);
        await c.page.keyboard.press("Control+Alt+`");
        await until("a new shell", async () => commands((await c.consoles(1))[0]), (all) => all.length === 0);
        const next = (await c.consoles(1))[0];
        await next.prompt.click();
        await c.page.keyboard.type("exit 3\n");
        await until("says why", () => next.frame.locator(".cell.info").last().innerText(), (s) => s === "Shell exited (3).");
        await c.command("Console: Start a New Shell");
        await until("another", async () => commands((await c.consoles(1))[0]), (all) => all.length === 0);
    });
});

test("a session to keep, or detach from", {skip}, async (t) => {
    const at = setUp();
    let c = await launch(at);
    after(() => c.close());
    /** Each session's folder, and what it's to do. */
    const sessions = async () => JSON.parse(list(at))
        .map((/** @type {any} */ s) => `${s.dir.split("/").pop()}: ${s.attached ? "attached" : s.closing ? "closing" : "detached"}${s.private ? ", private" : ""}`)
        .sort().join("; ");
    const p = await c.panel();
    await p.run("cd src");
    await c.command("Console: New Console in Editor Area");
    const e = (await c.consoles(2)).find((x) => x.frame !== p.frame);
    if (!e) throw new Error("no console in an editor tab");
    await e.run("cd /tmp");

    await t.test("is private, till it's to be kept, and again after", async () => {
        await until("private", sessions, (s) => s === "src: attached, private; tmp: attached, private");
        await c.command("Console: Keep Session When VS Code Closes");
        await until("kept", sessions, (s) => s === "src: attached, private; tmp: attached");
        await c.command("Console: End Session When VS Code Closes");
        await until("private", sessions, (s) => s === "src: attached, private; tmp: attached, private");
        await c.command("Console: Keep Session When VS Code Closes");
        await until("kept", sessions, (s) => s === "src: attached, private; tmp: attached");
    });

    await t.test("stays, as VS Code closes, and is there when it's back", async () => {
        await c.close();
        await until("left", sessions, (s) => s === "src: closing, private; tmp: detached");
        c = await launch(at);
        await until("back", sessions, (s) => s === "src: attached, private; tmp: attached");
    });

    await t.test("stays, detached from, and its place closes", async () => {
        await c.page.locator(".part.panel").getByRole("button", {name: /More Actions|Views and More Actions/}).first().click();
        await c.page.locator(".monaco-menu .action-label", {hasText: "Detach Session"}).click();
        await until("closed", () => c.shows("panel"), (v) => !v);
        await until("detached", sessions, (s) => s === "src: detached; tmp: attached");
        await c.command("Console: Attach to Session...", {stays: true});
        await c.page.locator(".quick-input-list .monaco-list-row", {hasText: "src"}).waitFor();
        await c.page.keyboard.press("Enter");
        await until("attached", sessions, (s) => s === "src: attached; tmp: attached");
    });

    await t.test("ends as its tab closes, though it was to be kept", async () => {
        await c.page.locator(".tab.active").click({button: "middle"});
        await until("closing", sessions, (s) => s === "src: closing; tmp: attached");
    });

    await t.test("is kept from the start, by the setting", async () => {
        c.set({"raggedyConsole.keepSessions": "always"});
        // Again, if VS Code hadn't read the setting yet.
        await until("kept", async () => {
            await c.command("Console: Start a New Shell");
            await c.page.waitForTimeout(500);
            return sessions();
        }, (s) => s.includes("attached") && !s.includes("private"));
    });
});
