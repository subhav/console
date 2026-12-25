// End-to-end harness: builds the server, starts it with a throwaway home
// and working directory, and opens the console in headless Chromium.
// Run with `npm run e2e`. Needs Go and Playwright (with its Chromium).
import {spawn, execFileSync} from "node:child_process";
import {mkdtempSync, mkdirSync, writeFileSync, readFileSync, existsSync, readdirSync, rmSync} from "node:fs";
import {createRequire} from "node:module";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {after} from "node:test";

const root = new URL("../..", import.meta.url).pathname;

/** @type {typeof import("playwright") | null} */
export const playwright = (() => {
    try {
        return createRequire(import.meta.url)("playwright");
    } catch {
        return null;
    }
})();

/** Why the tests are skipped, if they are. */
export const skip = playwright ? false : "Playwright isn't installed (npm i --no-save playwright && npx playwright install chromium)";

let built = "";
export function build() {
    if (!built) {
        built = join(tempDir("build"), "console");
        execFileSync("go", ["build", "-o", built, "./cmd/console"], {cwd: root, stdio: "inherit"});
    }
    return built;
}

/** @type {string[]} */
const temporary = [];
process.on("exit", () => {
    for (const dir of temporary) rmSync(dir, {recursive: true, force: true, maxRetries: 3});
});

/** A new directory, till the test file ends. @param {string} what it's for */
export function tempDir(what) {
    const dir = mkdtempSync(join(tmpdir(), `console-e2e-${what}-`));
    temporary.push(dir);
    return dir;
}

/**
 * Waits for something outside a page, a while at most.
 * @param {() => boolean} done
 */
export async function until(done) {
    for (let i = 0; i < 125 && !done(); i++) await new Promise((r) => setTimeout(r, 20));
}

/**
 * The sessions running, as console sessions lists them, a line each.
 * @param {Record<string, string>} env the server's
 */
export function sessions(env) {
    return execFileSync(build(), ["sessions"], {env, encoding: "utf8"}).trim().split("\n").slice(1);
}

/**
 * Starts the console serving, by console web, or another command; closed
 * after the test file.
 * @param {{env?: Record<string, string>, command?: string[], args?: string[], bin?: string}} [opts]
 *     bin: a directory with other programs for it to find, such as fakeSSH's
 */
export async function startServer({env = {}, command = ["web", "-addr", "127.0.0.1:0"], args = [], bin} = {}) {
    const home = tempDir("home");
    const dir = join(home, "project");
    mkdirSync(dir);
    // Sessions' sockets, of these tests' own; and the sessions, which
    // outlive the app, end after them.
    const runtime = join(home, "run");
    mkdirSync(runtime, {mode: 0o700});
    env = {...process.env, HOME: home, LANG: "C.UTF-8", XDG_RUNTIME_DIR: runtime, ...bin ? {PATH: `${bin}:${process.env.PATH}`} : {}, ...env};
    const proc = spawn(build(), [...command, ...args, "-web_dir", join(root, "web"), "-dir", dir], {env, stdio: ["ignore", "ignore", "pipe"]});
    after(() => {
        proc.kill();
        const socks = join(runtime, "raggedy-console");
        for (const name of existsSync(socks) ? readdirSync(socks) : []) {
            if (!name.endsWith(".sock")) continue;
            try {
                execFileSync(build(), ["sessions", "-kill", name.slice(0, -5)], {env, stdio: "ignore"});
            } catch {
                // It ended by itself first.
            }
        }
    });
    const url = await new Promise((resolve, reject) => {
        let log = "";
        proc.stderr.on("data", (d) => {
            log += d;
            const m = log.match(/Open (http:\/\/\S+)/);
            if (m) resolve(m[1]);
        });
        proc.on("exit", (code) => reject(new Error(`server exited ${code}: ${log}`)));
    });
    return {url, home, dir, proc, env};
}

/**
 * An ssh, in bin, that runs the command here, in the home directory, as ssh
 * would there; or fails, as a network does, while there's a file fail.
 */
export function fakeSSH() {
    const bin = tempDir("ssh");
    const fail = join(bin, "fail");
    writeFileSync(join(bin, "ssh"), `#!/bin/sh
if [ -e ${fail} ]; then sleep 0.5; echo 'client_loop: send disconnect: Connection reset' >&2; exit 255; fi
[ "$1" = -C ] && shift
cd && eval "exec $2"
`, {mode: 0o755});
    return {bin, fail};
}

/**
 * Starts the console with a window (console), whose browser only says how
 * it was asked to open one; closed after the test file.
 * @param {{env?: Record<string, string>, args?: string[], bin?: string}} [opts]
 */
export async function startApp({env = {}, args = [], bin = tempDir("bin")} = {}) {
    const asked = join(bin, "asked");
    writeFileSync(join(bin, "google-chrome"), `#!/bin/sh\nprintf '%s\\n' "$@" > ${asked}\n`, {mode: 0o755});
    // What the app opens in the default browser, it says in bin/opened.
    writeFileSync(join(bin, "xdg-open"), `#!/bin/sh\nprintf '%s\\n' "$@" >> ${join(bin, "opened")}\n`, {mode: 0o755});
    const config = tempDir("config");
    const server = await startServer({env: {WSL_DISTRO_NAME: "", XDG_CONFIG_HOME: config, DISPLAY: ":0", ...env}, command: [], args, bin});
    await until(() => existsSync(asked));
    const asks = readFileSync(asked, "utf8").trim().split("\n");
    return {args: asks, url: asks[0].replace(/^--app=/, ""), proc: server.proc, env: server.env, bin};
}

let browser = /** @type {import("playwright").Browser | null} */ (null);
// At the top level: after the whole file, not the test that first opens one.
after(() => browser?.close());

/**
 * Opens the console on a new page: a new connection, so a new shell.
 * @param {string} url
 * @param {{mac?: boolean, colorScheme?: "light" | "dark", viewport?: {width: number, height: number}, origin?: string, platform?: "windows" | "gnome" | "mac", started?: boolean}} [opts]
 *     origin: serve the client from there, as console.exe's window does
 *     (from http://wails.localhost), not from the server; started: wait
 *     for the shell to start, as it does unless false; platform: whose window it looks as (platform.js)
 */
export async function open(url, {mac = false, colorScheme = "light", viewport = {width: 800, height: 500}, origin, platform, started = true} = {}) {
    if (!playwright) throw new Error(String(skip));
    if (!browser) {
        // As console.exe's window does, whose page, from its own origin,
        // connects to a server on 127.0.0.1 (see native_windows.go).
        browser = await playwright.chromium.launch({args: ["--disable-features=LocalNetworkAccessChecks"]});
    }
    const context = await browser.newContext({viewport, colorScheme, permissions: ["clipboard-read", "clipboard-write"]});
    if (mac) await context.addInitScript(() => Object.defineProperty(Navigator.prototype, "platform", {get: () => "MacIntel"}));
    if (platform) await context.addInitScript((name) => sessionStorage.setItem("platform", name), platform);
    if (origin) {
        await context.route(`${origin}/**`, (route) => {
            const path = new URL(route.request().url()).pathname;
            route.fulfill({path: join(root, "web", path === "/" ? "index.html" : path)});
        });
        const server = new URL(url);
        const launch = new URLSearchParams(server.hash.slice(1));
        launch.set("server", server.host);
        launch.delete("app"); // which is a browser's
        launch.delete("gtk"); // which is as this computer's desktop is
        url = `${origin}/#${launch}`;
    }
    const page = await context.newPage();
    /** @type {string[]} */
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.goto(url);
    if (started) await page.waitForSelector(".current .cm-content");
    return new Console(page, errors);
}

/**
 * Opens the app's window, as console.exe's page, which posts messages to it.
 * @param {string} url
 * @param {"windows" | "gnome" | "mac"} [platform]
 * @param {boolean} [webkit] whether it's in WebKit, whose app shows the
 *     system's menus, not a browser or WebView2, whose page draws its own
 */
export async function openWindow(url, platform = "windows", webkit = false) {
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

/** @param {Console} c */
export async function windowOf(c) {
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
        /** What the page has asked of the app that starts with m. @param {string} m */
        asked: (m) => page.evaluate((m) => /** @type {any} */ (window).asked.filter((/** @type {string} */ a) => a.startsWith(m)), m),
        /** Waits till it has asked for something. @param {string} m */
        asks: (m) => page.waitForFunction((m) => /** @type {any} */ (window).asked.some((/** @type {string} */ a) => a.startsWith(m)), m),
        /** The place of the last window it has asked for. */
        newWindow: async () => Object.fromEntries(new URLSearchParams((await w.asked("new:")).at(-1)?.slice("new:".length))),
        /** Tells the page something, as the app does: see Told in src/window.js. @param {string} what @param {any} detail */
        tell: (what, detail) => page.evaluate(([what, detail]) => dispatchEvent(new CustomEvent(what, {detail})), [what, detail]),
        /** Chooses from the window's menu. @param {string} name */
        async menu(name) {
            await page.getByRole("button", {name: "Menu"}).click();
            await page.getByRole("menuitem", {name}).click();
        },
        /** Drags from a place to another. @param {number[]} from @param {number[]} to */
        async drag([x, y], [toX, toY]) {
            await page.mouse.move(x, y);
            await page.mouse.down();
            await page.mouse.move(toX, toY, {steps: 4});
            await page.mouse.up();
        },
        focused: () => page.evaluate(() => document.activeElement?.closest(".tab-page:not(.behind) .cell.current") !== null),
        /** The address, as it's shown. @param {string} want */
        async at(want) {
            await page.waitForFunction((want) => /** @type {any} */ (document.querySelector("rag-nav input")).value === want, want, {timeout: 5000})
                .catch(async () => assert.equal(await w.address.inputValue(), want));
        },
    };
    return w;
}

/** A page with the console, and ways to drive it. */
export class Console {
    /**
     * @param {import("playwright").Page} page
     * @param {string[]} errors uncaught page errors
     */
    constructor(page, errors) {
        this.page = page;
        this.errors = errors;
        this.prompt = page.locator(".current .cm-content");
    }

    /**
     * Evaluates fn in the page, with the console element.
     * @template T
     * @param {(el: any, arg?: any) => T} fn
     * @param {any} [arg]
     */
    eval(fn, arg) {
        return this.page.locator("rag-console").evaluate(fn, arg);
    }

    /** Waits until no command runs. */
    idle() {
        return this.page.waitForFunction(() => !document.querySelector("rag-console").session.running, null, {timeout: 10_000});
    }

    /** Types a command at the prompt and runs it; with wait, until it's done. */
    async run(command, {wait = true} = {}) {
        await this.prompt.click();
        await this.page.keyboard.type(command);
        await this.page.keyboard.press("Enter");
        if (wait) await this.idle();
    }

    /** Detaches from the session, by the palette. */
    async detach() {
        await this.press("Control+Shift+P");
        await this.page.locator("rag-picker .choice", {hasText: "Detach session"}).click();
        await this.page.getByText("Detached: the session is still running.").waitFor();
    }

    /** The prompt's text. */
    doc() {
        return this.eval((el) => el.prompt.state.doc.toString());
    }

    /** The text of the last command's output. */
    lastOutput() {
        return this.page.locator(".command").last().locator(".cell.stdout > .body, .cell.stderr > .body").allInnerTexts().then((t) => t.map((s) => s.replace(/\n$/, "")).join("\n"));
    }

    /** The selected command's input, or null at the prompt. */
    selected() {
        return this.eval((el) => el.selection.selected?.input ?? null);
    }

    /** @param {string} key as Playwright writes it: "Control+k" */
    press(key) {
        return this.page.keyboard.press(key);
    }
}
