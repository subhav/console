// End-to-end harness: builds the server, starts it with a throwaway home
// and working directory, and opens the console in headless Chromium.
// Run with `npm run e2e`. Needs Go and Playwright (with its Chromium).
import {spawn, spawnSync, execFileSync} from "node:child_process";
import {mkdtempSync, mkdirSync, writeFileSync, readFileSync, existsSync, readdirSync, rmSync} from "node:fs";
import {createRequire} from "node:module";
import {tmpdir} from "node:os";
import {join} from "node:path";
import assert from "node:assert/strict";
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

/** Why tests of a shell are, if they are. @param {string} shell */
export function skipWithout(shell) {
    return skip || spawnSync(shell, ["--version"]).status !== 0 && `no ${shell}`;
}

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
 * @param {{env?: Record<string, string>, command?: string[], args?: string[], bin?: string, settings?: object}} [opts]
 *     bin: a directory with other programs for it to find, such as fakeSSH's
 */
export async function startServer({env = {}, command = ["web", "-addr", "127.0.0.1:0"], args = [], bin, settings} = {}) {
    const home = tempDir("home");
    const dir = join(home, "project");
    mkdirSync(dir);
    // Sessions' sockets, of these tests' own; and the sessions, which
    // outlive the app, end after them.
    const runtime = join(home, "run");
    mkdirSync(runtime, {mode: 0o700});
    env = {...process.env, HOME: home, LANG: "C.UTF-8", XDG_RUNTIME_DIR: runtime, ...bin ? {PATH: `${bin}:${process.env.PATH}`} : {}, ...env};
    if (settings) {
        const config = join(home, ".config/raggedy-console");
        mkdirSync(config, {recursive: true});
        writeFileSync(join(config, "settings.json"), JSON.stringify(settings));
        env.XDG_CONFIG_HOME = join(home, ".config");
    }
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
/** What pages failed with, that nothing caught. @type {string[]} */
const errors = [];
// At the top level: after the whole file, not the test that first opens one.
after(async () => {
    await browser?.close();
    assert.deepEqual(errors, [], "errors in pages");
});

/**
 * A context of the browser's, which is started for the first.
 * @param {import("playwright").BrowserContextOptions} options
 */
export async function newContext(options) {
    if (!playwright) throw new Error(String(skip));
    // As console.exe's window does, whose page, from its own origin,
    // connects to a server on 127.0.0.1 (see native_windows.go).
    browser ??= await playwright.chromium.launch({args: ["--disable-features=LocalNetworkAccessChecks"]});
    return browser.newContext({permissions: ["clipboard-read", "clipboard-write"], ...options});
}

/** A page in one. @param {import("playwright").BrowserContext} context */
export async function newPage(context) {
    const page = await context.newPage();
    page.on("pageerror", (e) => errors.push(e.stack ?? e.message));
    return page;
}

/**
 * Opens the console on a new page: a new connection, so a new shell.
 * @param {string} url
 * @param {{mac?: boolean, colorScheme?: "light" | "dark", viewport?: {width: number, height: number}, native?: boolean, platform?: "windows" | "gnome" | "mac", started?: boolean}} [opts]
 *     native: as a window of the app's own is, not a browser's (but over a
 *     port, as those aren't: see connect in app.js); started: wait
 *     for the shell to start, as it does unless false; platform: whose window it looks as (platform.js)
 */
export async function open(url, {mac = false, colorScheme = "light", viewport = {width: 800, height: 500}, native, platform, started = true} = {}) {
    const context = await newContext({viewport, colorScheme});
    if (mac) await context.addInitScript(() => Object.defineProperty(Navigator.prototype, "platform", {get: () => "MacIntel"}));
    if (platform) await context.addInitScript((name) => sessionStorage.setItem("platform", name), platform);
    if (native) {
        const at = new URL(url);
        const launch = new URLSearchParams(at.hash.slice(1));
        launch.delete("app"); // which is a browser's
        launch.delete("gtk3"); // which is as this computer's desktop is
        at.hash = String(launch);
        url = at.href;
    }
    const page = await newPage(context);
    await page.goto(url);
    if (started) await page.waitForSelector(".current .cm-content");
    return new Console(page);
}

/**
 * Opens the app's window, as console.exe's page, which posts messages to it.
 * @param {string} url
 * @param {"windows" | "gnome" | "mac"} [platform]
 * @param {boolean} [webkit] whether it's in WebKit, whose app shows the
 *     system's menus, not a browser or WebView2, whose page draws its own
 */
export async function openWindow(url, platform = "windows", webkit = false) {
    const c = await open(url, {native: true, platform, mac: platform === "mac"});
    await c.page.addInitScript((webkit) => {
        window.asked = [];
        const host = {postMessage: (m) => window.asked.push(m)};
        if (webkit) window.webkit = {messageHandlers: {external: host}};
        else window.chrome = {webview: host};
    }, webkit);
    await c.page.reload();
    return windowOf(c);
}

/** The app's window, once its tab in front has a prompt. @param {Console} c */
export async function windowOf({page}) {
    page.setDefaultTimeout(8000);
    const w = new Window(page);
    await w.prompt.waitFor();
    return w;
}

/** A page with a console, and ways to drive it. */
export class Console {
    /**
     * @param {import("playwright").Page} page
     * @param {string} [at] where the console is in it
     */
    constructor(page, at = "rag-console") {
        this.page = page;
        this.at = at;
        this.front = page.locator(at);
        this.prompt = this.front.locator(".current .cm-content");
        /** The last command. */
        this.last = this.front.locator(".command").last();
    }

    /**
     * Evaluates fn in the page, with the console element.
     * @template T
     * @param {(el: any, arg?: any) => T} fn
     * @param {any} [arg]
     */
    eval(fn, arg) {
        return this.front.evaluate(fn, arg);
    }

    /**
     * Waits until fn, in the page, is true of the console element.
     * @param {(el: any, arg?: any) => any} fn
     * @param {any} [arg]
     */
    when(fn, arg) {
        return this.page.waitForFunction(`(${fn})(document.querySelector(${JSON.stringify(this.at)}), ${JSON.stringify(arg)})`);
    }

    /** Waits until there's a shell, and no command runs. */
    idle() {
        return this.when((el) => el.session.connected && el.session.dir && !el.session.running);
    }

    /** Types a command at the prompt and runs it. @param {string} command */
    async start(command) {
        await this.prompt.click();
        await this.type(command);
        await this.press("Enter");
    }

    /** Runs a command, until it's done. @param {string} command */
    async run(command) {
        await this.start(command);
        await this.idle();
    }

    /** Waits for the command that runs to run a program. @param {string} name */
    job(name) {
        return this.when((el, name) => el.session.running?.job?.name === name, name);
    }

    /** Waits until keys go to a program that reads them itself. */
    raw() {
        return this.page.waitForFunction(() => document.activeElement?.classList.contains("raw-input"));
    }

    /** Whether the prompt has the focus. */
    focused() {
        return this.prompt.evaluate((el) => el === document.activeElement);
    }

    /** The prompt's text. */
    doc() {
        return this.eval((el) => el.prompt.state.doc.toString());
    }

    /** Empties the prompt. */
    clear() {
        return this.eval((el) => el.prompt.dispatch({changes: {from: 0, to: el.prompt.state.doc.length}}));
    }

    /** How far the prompt is below the top of the view. */
    promptTop() {
        return this.eval((el) => Math.round(el.querySelector(".cell.current").getBoundingClientRect().top - el.querySelector(".cells").getBoundingClientRect().top));
    }

    /** The text of the last command's output. */
    async output() {
        const cells = await this.last.locator(".cell.stdout > .body, .cell.stderr > .body").allInnerTexts();
        return cells.map((s) => s.replace(/\n$/, "")).join("\n");
    }

    /** The last command's cells, but for its input: what each is, and its text. */
    cells() {
        return this.last.locator(".cell:not(.input):not([hidden])").evaluateAll((els) =>
            els.map((el) => [el.classList[1], el.querySelector(".body")?.textContent?.trim()]));
    }

    /** The selected command's input, or null at the prompt. */
    selected() {
        return this.eval((el) => el.selection.selected?.input ?? null);
    }

    /** The session's id. */
    id() {
        return this.eval((el) => el.session.id);
    }

    /** Detaches from the session, by the palette. */
    async detach() {
        await this.press("Control+Shift+P");
        await this.page.locator(".picker .choice", {hasText: "Detach session"}).click();
        await this.page.getByText("Detached: the session is still running.").waitFor();
    }

    /** @param {string} key as Playwright writes it: "Control+k" */
    press(key) {
        return this.page.keyboard.press(key);
    }

    /** @param {string} text */
    type(text) {
        return this.page.keyboard.type(text);
    }

    /** Takes a picture to look at, in the folder $SHOTS, if that's set. @param {string} name */
    async shot(name) {
        if (process.env.SHOTS) await this.page.screenshot({path: join(process.env.SHOTS, `${name}.png`)});
    }
}

/** The app's window: the console is that of the tab in front. */
export class Window extends Console {
    /** @param {import("playwright").Page} page */
    constructor(page) {
        super(page, ".tab-page:not(.behind, .aside) rag-console");
        this.tabs = page.locator("rag-tabbar .tab");
        this.address = page.locator("rag-navbar input");
        this.offered = page.locator("rag-navbar .offered [role=option]");
        this.sessions = page.locator(".picker.under [role=option]");
    }

    /** Waits for a tab to be in front. @param {number} n from 1 */
    shows(n) {
        return this.page.locator(`rag-tabbar .tab:nth-child(${n})[aria-selected=true]`).waitFor();
    }

    /** Waits for the tabs' labels. @param {string[]} want */
    async labeled(want) {
        const labels = this.page.locator("rag-tabbar .tab .label");
        await this.page.waitForFunction((want) => [...document.querySelectorAll("rag-tabbar .tab .label")].map((e) => e.textContent).join() === want, want.join(), {timeout: 5000})
            .catch(async () => assert.deepEqual(await labels.allInnerTexts(), want));
    }

    /** Waits for the address, as it's shown. @param {string} want */
    async addressed(want) {
        await this.page.waitForFunction((want) => document.querySelector("rag-navbar input")?.value === want, want, {timeout: 5000})
            .catch(async () => assert.equal(await this.address.inputValue(), want));
    }

    /** What the page has asked of the app that starts with m. @param {string} m */
    asked(m) {
        return this.page.evaluate((m) => window.asked.filter((a) => a.startsWith(m)), m);
    }

    /** What it has said of a tab dragged out of its strip, in order. */
    async carried() {
        return (await this.asked("carry:")).map((m) => JSON.parse(m.slice("carry:".length)));
    }

    /** Waits till it has asked for something. @param {string} m */
    asks(m) {
        return this.page.waitForFunction((m) => window.asked.some((a) => a.startsWith(m)), m);
    }

    /** The place of the last window it has asked for. */
    async newWindow() {
        return Object.fromEntries(new URLSearchParams((await this.asked("new:")).at(-1)?.slice("new:".length)));
    }

    /** Tells the page something, as the app does: see Told in src/app/window.js. @param {string} what @param {any} detail */
    tell(what, detail) {
        return this.page.evaluate(([what, detail]) => dispatchEvent(new CustomEvent(what, {detail})), [what, detail]);
    }

    /** Chooses from the window's menu. @param {string} name */
    async menu(name) {
        await this.page.getByRole("button", {name: "Menu"}).click();
        await this.page.getByRole("menuitem", {name}).click();
    }

    /** Drags from a place to another. @param {number[]} from @param {number[]} to */
    async drag([x, y], [toX, toY]) {
        await this.page.mouse.move(x, y);
        await this.page.mouse.down();
        await this.page.mouse.move(toX, toY, {steps: 4});
        await this.page.mouse.up();
    }
}

/** A picture of a pixel: a PNG, in base64. */
export const PIXEL = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC";

/**
 * Whether what a blob: address names is no longer kept.
 * @param {import("playwright").Page} page
 * @param {string | null} src
 */
export const freed = (page, src) => page.evaluate((src) => fetch(src ?? "").then(() => false, () => true), src);
