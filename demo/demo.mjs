// Records the demo: the real app's page, in windows on a drawn desktop.
// With EXTENDED=1, with editing command lines and answering programs too.
import {execFileSync, spawn} from "node:child_process";
import {cpSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {test} from "node:test";
const WEB = process.env.WEB, D = process.env.DEMO, OUT = process.env.OUT;
const {startServer, playwright, build} = await import(`${WEB}/e2e/harness.js`);
const EXTENDED = Boolean(process.env.EXTENDED);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
mkdirSync(OUT, {recursive: true});

test("demo", {timeout: 300_000}, async () => {
    const tmp = mkdtempSync("/tmp/console-demo-");
    const remote = join(tmp, "ada"), bin = join(tmp, "bin");
    mkdirSync(bin); mkdirSync(join(remote, "run"), {recursive: true, mode: 0o700}); mkdirSync(join(remote, "model"));
    // A host that's this machine, with a home of its own.
    writeFileSync(join(bin, "ssh"), `#!/bin/sh\n[ "$1" = -C ] && shift\nexport HOME=${remote} XDG_RUNTIME_DIR=${remote}/run XDG_CACHE_HOME=${remote}/.cache\ncd && eval "exec $2"\n`, {mode: 0o755});
    writeFileSync(join(remote, "model", "train.sh"), `#!/bin/sh\necho "Training on 4 GPUs"\ni=0\nwhile [ $i -lt 4000 ]; do i=$((i+20)); echo "step $i  loss 0.$((9000/(i/20+10)+110))"; sleep 0.35; done\n`, {mode: 0o755});
    const env = {PATH: `${bin}:${process.env.PATH}`, GOCACHE: join(tmp, "gocache"), GOFLAGS: "-mod=mod", DISPLAY: "", WAYLAND_DISPLAY: "", XDG_CONFIG_HOME: join(tmp, "config"), VISUAL: "", EDITOR: ""};
    const {url, home, dir} = await startServer({env});
    writeFileSync(join(home, ".vimrc"), "syntax on\nset background=light number ts=4 noswapfile viminfo=\n");
    if (EXTENDED) {
        // It asks for a password as sudo does, and does nothing.
        writeFileSync(join(bin, "sudo"), `#!/bin/bash\nread -rsp "[sudo] password for ada: " _ </dev/tty 2>/dev/tty; echo >/dev/tty; sleep .5\n`, {mode: 0o755});
        writeFileSync(join(home, ".bash_history"), ["git switch -c match-users", "go test -run TestMatch ./...", "tar czf docs.tgz docs && tar tf docs.tgz", "git stash list", "go vet ./...", "git fetch --all", "start=$(date +%s)", "git status -s"].join("\n") + "\n");
    }
    writeFileSync(join(home, ".gitconfig"), "[safe]\n directory = *\n");
    execFileSync("bash", [join(D, "project.sh"), join(home, "router"), home], {stdio: "inherit"});
    try { execFileSync("go", ["test", "./..."], {cwd: join(home, "router"), env: {...process.env, ...env, HOME: home}, stdio: "ignore"}); } catch {}

    // Redrawing only part of a tile can leave a line of what was there, at this scale.
    const browser = await playwright.chromium.launch({args: ["--disable-features=LocalNetworkAccessChecks", "--force-device-scale-factor=1.5", "--window-size=1280,720",
        "--disable-partial-raster"]});
    const context = await browser.newContext({viewport: null, colorScheme: "light", permissions: ["clipboard-read", "clipboard-write"]});
    await context.addInitScript(() => {
        if (window.top === window) return;
        const own = window.name + ":", {getItem, setItem, removeItem} = Storage.prototype;
        Storage.prototype.getItem = function (k) { return getItem.call(this, own + k); };
        Storage.prototype.setItem = function (k, v) { return setItem.call(this, own + k, v); };
        Storage.prototype.removeItem = function (k) { return removeItem.call(this, own + k); };
        Object.defineProperty(window, "chrome", {value: {webview: {postMessage: (m) => window.top.fromWindow(window.name, String(m))}}});
        addEventListener("DOMContentLoaded", () => {
            const s = document.createElement("style");
            s.textContent = `:root{--mono:"JetBrains Mono"!important;--ui:Inter!important;--chrome-font:14px Inter!important} *{cursor:none!important;font-variant-ligatures:none!important}`;
            document.documentElement.append(s);
        });
        sessionStorage.setItem("platform", "gnome");
        localStorage.setItem("panel-width", "560");
    });
    await context.route("http://wails.localhost/**", (route) => {
        const path = new URL(route.request().url()).pathname;
        route.fulfill({path: path === "/stage.html" ? join(D, "stage.html") : join(WEB, path === "/" ? "index.html" : path)});
    });
    const page = await context.newPage();
    page.on("pageerror", (e) => console.log("page error:", e.message));
    await page.goto("http://wails.localhost/stage.html");
    await sleep(500);

    const server = new URL(url);
    const hash = (place) => {
        const p = new URLSearchParams(server.hash.slice(1));
        p.set("server", server.host); p.delete("app"); p.delete("gtk"); p.set("local", "laptop"); p.set("to", "laptop"); p.set("text", "15");
        for (const [k, v] of Object.entries(place)) p.set(k, v);
        return String(p);
    };
    let at = {x: 640, y: 420};
    const cursor = (x, y) => page.evaluate(([x, y]) => (document.getElementById("cur").style.transform = `translate(${x - 2}px,${y - 2}px)`), [x, y]);
    const move = async (x, y, ms = 450) => {
        const from = at, start = Date.now();
        for (;;) {
            const t = Math.min(1, (Date.now() - start) / ms), e = t < .5 ? 2 * t * t : 1 - (2 - 2 * t) ** 2 / 2;
            at = {x: from.x + (x - from.x) * e, y: from.y + (y - from.y) * e};
            await Promise.all([page.mouse.move(at.x, at.y), cursor(at.x, at.y)]);
            if (t === 1) return;
            await sleep(12);
        }
    };
    const press = async () => { await page.mouse.down(); await sleep(60); await page.mouse.up(); };
    /** Clicks at part dx of its width, having paused there; then does before, if any. */
    const click = async (locator, dx = .5, pause = 220, before) => {
        const b = await locator.boundingBox();
        await move(b.x + b.width * dx, b.y + b.height / 2, 650);
        await sleep(pause); await before?.();
        await press();
    };
    const type = async (text, ms = 60) => { for (const ch of text) { await page.keyboard.type(ch); await sleep(ms * (.6 + Math.random() * .8)); } };
    const enter = async (wait = 260) => { await sleep(wait); await page.keyboard.press("Enter"); };
    const caption = (t, ...keys) => page.evaluate((a) => caption(...a), [t, ...keys]);
    const win = (name) => page.frameLocator(`#${name} iframe`);
    const frame = (name) => page.frames().find((f) => f.name() === name);
    const idle = (name) => frame(name).waitForFunction(() => { const c = [...document.querySelectorAll("rag-console")].at(-1); return c && !c.session.running; }, null, {timeout: 30_000});
    const active = (name, on) => frame(name)?.evaluate((on) => dispatchEvent(new CustomEvent("frame", {detail: {active: on, buttons: ":minimize,maximize,close"}})), on);
    const openWin = async (name, place, x, y, w, h) => {
        await page.evaluate((a) => openWin(...a), [name, hash(place), x, y, w, h]);
        await win(name).locator(".current .cm-content").first().waitFor({timeout: 30_000});
        await active(name, true);
        await sleep(250);
        await page.evaluate((n) => show(n), name);
        await win(name).locator(".current .cm-content").first().focus();
    };
    // Times, in seconds from the recording's start: scenes, and waits to cut.
    let rec, began = 0; const marks = [], cuts = [], frames = [];
    const now = () => (Date.now() - began) / 1000;
    let n = 0;
    const scene = async (name) => { marks.push([name, now()]); console.log(name, now().toFixed(1)); };
    const still = async (name) => { if (process.env.STILLS) await page.screenshot({path: join(OUT, `${String(++n).padStart(2, "0")}-${name}.png`)}); };
    const cut = async (f) => { const from = now(); await f(); cuts.push([from, now()]); };

    await cursor(at.x, at.y);
    // Warm the host's copy of the console, which the first connection makes.
    await page.evaluate((a) => openWin(...a), ["warm", hash({host: "devbox", to: "devbox"}), 0, 0, 900, 500]);
    await win("warm").locator(".current .cm-content").waitFor({timeout: 60_000});
    await page.evaluate(() => shut("warm"));
    await openWin("main", {dir: join(home, "router")}, 90, 44, 1100, 566);
    await page.evaluate(() => { const d = document.getElementById("main"); d.classList.add("off"); });
    await sleep(500);
    if (!process.env.STILLS) {
        rec = await context.newCDPSession(page);
        mkdirSync(join(OUT, "frames"), {recursive: true});
        rec.on("Page.screencastFrame", ({data, metadata, sessionId}) => {
            rec.send("Page.screencastFrameAck", {sessionId}).catch(() => {});
            const name = `${String(frames.length).padStart(5, "0")}.jpg`;
            frames.push([name, metadata.timestamp]);
            writeFileSync(join(OUT, "frames", name), Buffer.from(data, "base64"));
        });
        await rec.send("Page.startScreencast", {format: "jpeg", quality: 92, maxWidth: 1920, maxHeight: 1080});
        await sleep(300);
    }
    began = Date.now();

    await scene("shell");
    await sleep(500); await page.evaluate(() => show("main")); await caption("Your shell, as a GUI");
    await sleep(1300);
    await type("ls"); await enter(); await sleep(1600);
    await still("shell");

    await scene("cells");
    await caption("Every command is a cell");
    await type("make test"); await enter(); await sleep(300); await idle("main"); await sleep(1600);
    await still("ran");
    const main = win("main"), test = main.locator(".command").last();
    await caption("Fold away what you don’t need");
    // Its gutter is as tall as the output, so where it's in view.
    const gutter = await test.locator(".cell.stdout > .gutter").boundingBox();
    await move(gutter.x + gutter.width / 2, 330, 800); await sleep(600);
    await still("gutter");
    await press(); await sleep(1700);
    await still("folded");
    await click(test.locator(".cell.stdout.collapsed .chip, .cell.stdout.collapsed button").first()); await sleep(1000);
    await still("unfolded");
    await caption("Search in just one command");
    await page.keyboard.press("Control+ArrowUp"); await sleep(400);
    await click(main.getByRole("button", {name: "Find", exact: true})); await sleep(250);
    await type("_test.go", 90); await sleep(1300);
    await still("found");

    await scene("error");
    await caption("Click straight to the error");
    await click(main.locator("a.link", {hasText: "router_test.go"}).first());
    await sleep(2800);
    await still("file");
    await click(main.getByRole("button", {name: "Close panel"})); await sleep(250);
    await click(main.getByRole("button", {name: "Close find"})); await sleep(250);
    await page.keyboard.press("Escape"); await sleep(120); await main.locator(".current .cm-content").first().focus(); await sleep(400);

    await scene("vim");
    await caption("Full-screen programs still work");
    move(1150, 560, 700); await type("vim +16 router.go"); await enter(); await sleep(1500);
    await still("vim");
    await type("fp", 160); await sleep(200); await type("cwpath.Clean(p)", 85); await sleep(400); await page.keyboard.press("Escape"); await sleep(600);
    await still("fixed");
    await type(":wq", 130); await enter(250); await sleep(300);
    await idle("main");
    await type("make test"); await enter(); await sleep(300); await idle("main"); await caption("Fixed"); await sleep(1900);
    await still("passes");

    if (EXTENDED) {
        await scene("edit");
        await caption("Complete a word", "Tab");
        await type("git diff ro", 80); await sleep(500); await page.keyboard.press("Tab"); await sleep(1100);
        await page.keyboard.press("ArrowDown"); await sleep(700);
        await still("complete");
        await page.keyboard.press("Enter"); await sleep(500); await enter(); await sleep(2300);
        await still("diff");
        await caption("Find a command from before", "Ctrl", "R"); await sleep(500);
        await page.keyboard.press("Control+r"); await sleep(900);
        await still("history");
        await type("tar", 170); await sleep(1300);
        await still("history-found");
        await page.keyboard.press("Enter"); await sleep(700);
        await caption("Change every match at once", "Ctrl", "D");
        const word = await frame("main").evaluate(() => {
            const line = document.querySelector(".current .cm-line"), at = line.textContent.indexOf("docs");
            const walk = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
            for (let n = walk.nextNode(), from = 0; n; from += n.length, n = walk.nextNode()) {
                if (at >= from + n.length) continue;
                const range = document.createRange(); range.setStart(n, at - from); range.setEnd(n, at - from + 4);
                const b = range.getBoundingClientRect(); return {x: b.x + b.width / 2, y: b.y + b.height / 2};
            }
        });
        const box = await page.locator("#main iframe").boundingBox();
        await move(box.x + word.x, box.y + word.y, 700); await sleep(200);
        await page.mouse.dblclick(at.x, at.y); await sleep(700);
        await page.keyboard.press("Control+d"); await sleep(450); await page.keyboard.press("Control+d"); await sleep(900);
        await still("cursors");
        await move(at.x + 60, at.y - 120, 400);
        await type("examples", 110); await sleep(900);
        await still("changed");
        await enter(); await sleep(2000);
        await still("tar");
    }

    await scene("log");
    await caption("Long output waits for you to read on");
    await type("git log"); await enter(); await sleep(1700);
    await still("log");
    await move(660, 330, 700);
    for (const n of [22, 26]) { for (let i = 0; i < n; i++) { await page.mouse.wheel(0, 90); await sleep(45); } await sleep(700); }
    await still("log-scrolled");
    await caption("Stop it once you’ve seen enough");
    await click(main.getByRole("button", {name: "Stop"}), .5, 600); await sleep(900);
    // To the end, which says how much was read.
    await move(660, 330, 500);
    for (let i = 0; i < 24; i++) { await page.mouse.wheel(0, 220); await sleep(35); }
    await sleep(1900);
    await still("log-stopped");

    if (EXTENDED) {
        await scene("asks");
        await caption("The prompt lights up when a program asks");
        await main.locator(".current .cm-content").first().focus();
        await type("rm -i examples.tgz", 65); await enter(); await sleep(2000);
        await still("asks");
        await type("y"); await sleep(300); await enter(); await sleep(1100);
        await still("answered");
        await caption("Passwords stay hidden");
        await type("sudo systemctl restart nginx", 60); await enter(); await sleep(1700);
        await still("password");
        await type("correct horse", 95); await sleep(700);
        await still("password-typed");
        await enter(); await sleep(1800);
        await still("restarted");
    }

    await scene("dark");
    await caption("Follows your system’s theme");
    // Off the commands: one it's on would lose its highlight as it fades.
    await move(660, 555, 600); await sleep(400);
    await page.evaluate(() => goDark()); await page.emulateMedia({colorScheme: "dark"}); await sleep(2300);
    await still("dark");

    await scene("remote");
    await caption("Type a host to open a shell there");
    await click(main.locator(".address .host")); await sleep(300);
    await type("devbox", 110); await sleep(700);
    await still("host");
    await enter(100);
    await cut(async () => {
        for (let i = 0; i < 40 && !(await page.evaluate(() => said.some(([w, m]) => w === "main" && m.startsWith("new:")))); i++) await sleep(50);
        await active("main", false);
        await openWin("dev", {host: "devbox", to: "devbox", dir: join(remote, "model")}, 150, 84, 1000, 500);
    });
    await sleep(900);
    await type("./train.sh"); await enter(300); await sleep(2600);
    await still("training");
    await caption("Detach, and it keeps running");
    await click(win("dev").getByRole("button", {name: "Menu", exact: true})); await sleep(250);
    await click(win("dev").locator("rag-menu:popover-open .item", {hasText: /detach window/i}), .3, 1100, () => still("menu"));
    // As the app does, as soon as the page asks.
    await page.waitForFunction(() => said.some(([w, m]) => w === "dev" && m === "close"), null, {polling: 5});
    await page.evaluate(() => shut("dev")); await active("main", true); await sleep(1500);
    await still("detached");
    await caption("Come back to it later");
    await click(main.locator(".address .host")); await sleep(250);
    await type("devbox", 90); await enter(300);
    await cut(async () => {
        await sleep(400); await active("main", false);
        await openWin("dev2", {host: "devbox", to: "devbox"}, 150, 84, 1000, 500);
        await sleep(600);
    });
    await sleep(800);
    await still("again");
    await click(win("dev2").locator(".tool.sessions:visible")); await sleep(250);
    await still("sessions");
    await click(win("dev2").locator("rag-picker .choice", {hasText: "train.sh"}).first(), .3, 900);
    await sleep(3200);
    await still("attached");

    await scene("end");
    await page.evaluate(() => { document.getElementById("cur").style.opacity = 0; caption(""); for (const d of document.querySelectorAll(".win")) d.classList.add("off"); document.getElementById("end").style.opacity = 1; });
    await sleep(3200);
    await still("end");
    marks.push(["done", now()]);
    writeFileSync(join(OUT, "marks.json"), JSON.stringify({began: began / 1000, marks, cuts, frames}));
    await rec?.send("Page.stopScreencast");
    await browser.close();
});
