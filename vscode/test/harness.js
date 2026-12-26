// Runs the extension in a real VS Code, driven by Playwright, as in
// web/e2e. VSCODE names its program (code, in a folder unpacked from
// code.visualstudio.com); without it, the tests are skipped.
import {execFileSync} from "node:child_process";
import {mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from "node:fs";
import {createRequire} from "node:module";
import {tmpdir} from "node:os";
import {join} from "node:path";

const root = new URL("..", import.meta.url).pathname;
const code = process.env.VSCODE ?? "";

/** @type {typeof import("playwright") | null} */
const playwright = (() => {
    try {
        return createRequire(import.meta.url)("playwright");
    } catch {
        return null;
    }
})();

export const skip = !code ? "VSCODE isn't set, to VS Code's program" : playwright ? false : "Playwright isn't installed";

/**
 * The sessions running, as console sessions lists them.
 * @param {{home: string, runtime: string}} at
 * @param {string[]} args for it
 */
export function sessions({home, runtime}, args = ["-json"]) {
    return execFileSync(join(root, "bin", "console"), ["sessions", ...args], {env: {...process.env, HOME: home, XDG_RUNTIME_DIR: runtime}, encoding: "utf8"});
}

/**
 * A home, a workspace in it, and VS Code's settings, for launch. It goes
 * at the end, with its sessions, which may be ones to keep.
 * @param {Record<string, unknown>} [settings]
 */
export function setUp(settings = {}) {
    execFileSync("npm", ["run", "--silent", "server"], {cwd: root, stdio: "inherit"});
    const home = mkdtempSync(join(tmpdir(), "console-vscode-"));
    const folder = join(home, "project");
    mkdirSync(join(folder, "src"), {recursive: true});
    writeFileSync(join(folder, "src", "main.py"), "one\ntwo\nthree = 3\nfour\n");
    mkdirSync(join(home, "data", "User"), {recursive: true});
    writeFileSync(join(home, "data", "User", "settings.json"), JSON.stringify({
        "security.workspace.trust.enabled": false,
        "workbench.startupEditor": "none",
        "workbench.enableExperiments": false,
        "chat.disableAIFeatures": true,
        "chat.commandCenter.enabled": false,
        "workbench.secondarySideBar.defaultVisibility": "hidden",
        "telemetry.telemetryLevel": "off",
        "update.mode": "none",
        "extensions.autoUpdate": false,
        "window.titleBarStyle": "custom",
        "window.dialogStyle": "custom",
        "raggedyConsole.shell": "bash",
        ...settings,
    }));
    const runtime = join(home, "run");
    mkdirSync(runtime, {mode: 0o700});
    const at = {home, folder, runtime};
    process.on("exit", () => {
        for (const {id} of JSON.parse(sessions(at))) {
            try {
                sessions(at, ["-kill", id]);
            } catch {} // it has just ended
        }
        rmSync(home, {recursive: true, force: true, maxRetries: 5});
    });
    return at;
}

/**
 * Starts VS Code on what setUp made: again, it's the same user's.
 * @param {ReturnType<typeof setUp>} at
 * @param {{extension?: string[]}} [opts] flags that load the extension,
 *     from the repo unless they say otherwise
 */
export async function launch(at, {extension = [`--extensionDevelopmentPath=${root}`]} = {}) {
    if (!playwright) throw new Error(String(skip));
    const app = await playwright._electron.launch({
        executablePath: code,
        args: [
            "--no-sandbox", "--disable-gpu", "--disable-updates", "--skip-welcome", "--skip-release-notes",
            `--user-data-dir=${join(at.home, "data")}`, `--extensions-dir=${join(at.home, "extensions")}`,
            ...extension, at.folder,
        ],
        env: {.../** @type {Record<string, string>} */ (process.env), HOME: at.home, XDG_RUNTIME_DIR: at.runtime, LANG: "C.UTF-8", DONT_PROMPT_WSL_INSTALL: "1"},
    });
    const page = await app.firstWindow();
    await page.waitForSelector(".monaco-workbench");
    return new Code(app, page, at);
}

/**
 * Waits until check is true, or has a value; or fails with what it last was.
 * @template T
 * @param {string} what
 * @param {() => Promise<T>} check
 * @param {(value: T) => boolean} [ok]
 */
export async function until(what, check, ok = Boolean) {
    let last;
    for (let i = 0; i < 100; i++) {
        // A page asked as it goes away may never answer.
        const late = new Promise((r) => setTimeout(r, 5000, new Error("no answer")));
        last = await Promise.race([check().catch((e) => e), late]);
        if (!(last instanceof Error) && ok(last)) return last;
        await new Promise((r) => setTimeout(r, 100));
    }
    throw new Error(`${what}: ${last instanceof Error ? last.message : JSON.stringify(last)}`);
}

/** VS Code, and ways to drive it. */
export class Code {
    /**
     * @param {import("playwright").ElectronApplication} app
     * @param {import("playwright").Page} page
     * @param {ReturnType<typeof setUp>} at
     */
    constructor(app, page, at) {
        this.app = app;
        this.page = page;
        this.at = at;
    }

    /**
     * Runs a command, by its title in the palette: again until it's there,
     * as VS Code starts.
     * @param {string} title
     * @param {{stays?: boolean}} [opts] stays: don't wait for the palette
     *     to close, as it asks for something next, or the window reloads
     */
    async command(title, {stays = false} = {}) {
        const widget = this.page.locator(".quick-input-widget");
        const row = widget.locator(".monaco-list-row", {hasText: title}).first();
        for (let tries = 0; ; tries++) {
            await this.page.keyboard.press("F1");
            await widget.locator("input[type=text]").fill(`>${title}`);
            if (await row.waitFor({timeout: 2000}).then(() => true, () => false)) break;
            if (tries === 10) throw new Error(`no command ${title}`);
            await this.page.keyboard.press("Escape");
        }
        await this.page.keyboard.press("Enter");
        if (!stays) await widget.waitFor({state: "hidden"});
    }

    /** The frames that show consoles, once there are count of them. */
    async consoles(count = 1, page = this.page) {
        for (let i = 0; i < 150; i++) {
            const all = [];
            for (const frame of page.frames()) {
                if (await frame.locator("rag-console .current").count().catch(() => 0)) all.push(new Console(page, frame));
            }
            if (all.length === count) return all;
            await new Promise((r) => setTimeout(r, 100));
        }
        throw new Error(`there aren't ${count} consoles`);
    }

    /** Opens the panel's console. */
    async panel() {
        await this.command("Console: Focus on Console View");
        return (await this.consoles())[0];
    }

    /** The console in an editor tab, with the panel's there too. */
    async editor() {
        for (const c of await this.consoles(2)) {
            if (!await c.frame.evaluate(() => document.documentElement.classList.contains("panel"))) return c;
        }
        throw new Error("no console in an editor tab");
    }

    /** The editor tabs' names, the active one's with a star. */
    tabs() {
        return this.page.locator(".tabs-container .tab").evaluateAll((all) => all.map((t) => /** @type {HTMLElement} */ (t).innerText + (t.classList.contains("active") ? "*" : "")));
    }

    /** What's shown of VS Code's own: the panel, the palette. @param {"panel" | "palette"} what */
    shows(what) {
        return this.page.locator(what === "panel" ? ".part.panel" : ".quick-input-widget").isVisible();
    }

    /** @param {string} text */
    copy(text) {
        return this.app.evaluate(({clipboard}, t) => clipboard.writeText(t), text);
    }

    copied() {
        return this.app.evaluate(({clipboard}) => clipboard.readText());
    }

    /** Changes the user's settings. @param {Record<string, unknown>} settings */
    set(settings) {
        const path = join(this.at.home, "data", "User", "settings.json");
        writeFileSync(path, JSON.stringify({...JSON.parse(readFileSync(path, "utf8")), ...settings}));
    }

    status() {
        return this.page.locator(".statusbar").innerText();
    }

    close() {
        return this.app.close();
    }
}

/** A console's frame. */
export class Console {
    /**
     * @param {import("playwright").Page} page
     * @param {import("playwright").Frame} frame
     */
    constructor(page, frame) {
        this.page = page;
        this.frame = frame;
        this.prompt = frame.locator(".current .cm-content");
        /** The last command. */
        this.last = frame.locator(".command").last();
    }

    /**
     * @template T
     * @param {(el: any, arg?: any) => T} fn
     * @param {any} [arg]
     */
    eval(fn, arg) {
        return this.frame.locator("rag-console").evaluate(fn, arg);
    }

    /** Whether the page and the element in it that takes keys have the focus. */
    focused() {
        return this.frame.evaluate(() => document.hasFocus() && document.activeElement !== document.body);
    }

    /** Types a command at the prompt and runs it. @param {string} command */
    async start(command) {
        // Again, if VS Code gives the focus to something else as it's clicked.
        await until("focused", async () => {
            await this.prompt.click();
            return this.focused();
        });
        await this.type(command);
        await this.press("Enter");
    }

    /** Runs a command, until it's done. @param {string} command */
    async run(command) {
        await this.start(command);
        await this.idle();
    }

    /** Waits until no command runs. Asked from here: a hidden page draws no frames, which Playwright's waiting takes. */
    idle() {
        return until("idle", () => this.eval((el) => el.session.commandList.length > 0 && !el.session.running));
    }

    /** The shell's folder, as the prompt's tooltip has it. */
    dir() {
        return this.frame.locator(".current .dir").getAttribute("title");
    }

    /** What the prompt shows of the shell's state. */
    state() {
        return this.frame.locator(".current .states > span").allInnerTexts();
    }

    doc() {
        return this.eval((el) => el.prompt.state.doc.toString());
    }

    /** The text of the last command's output. */
    async output() {
        return (await this.last.locator(".cell.stdout > .body, .cell.stderr > .body").allInnerTexts()).join("\n").trim();
    }

    /** What was run, of the commands kept. @returns {Promise<string[]>} */
    commands() {
        return this.eval((el) => el.session.commandList.map((/** @type {any} */ c) => c.input));
    }

    /** @param {string} key */
    press(key) {
        return this.page.keyboard.press(key);
    }

    /** @param {string} text */
    type(text) {
        return this.page.keyboard.type(text);
    }
}
