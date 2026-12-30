// The phone's page (src/phone/), at an address of its own: pairing, the
// sessions, and one of them, by touch.
import {after, test} from "node:test";
import assert from "node:assert/strict";
import {createServer} from "node:net";
import {readFileSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {newContext, newPage, open, openWindow, playwright, skip, startServer} from "./harness.js";

/** A port no one listens on. @returns {Promise<number>} */
const freePort = () => new Promise((resolve) => {
    const s = createServer().listen(0, "127.0.0.1", () => {
        const {port} = /** @type {import("node:net").AddressInfo} */ (s.address());
        s.close(() => resolve(port));
    });
});

const port = await freePort();
const at = `http://localhost:${port}`;
const server = skip ? undefined : await startServer({
    env: {SHELL: "/bin/bash"},
    args: ["-phone_addr", `127.0.0.1:${port}`, "-agent", `${process.execPath} ${new URL("fake-agent.js", import.meta.url).pathname}`],
    settings: {experiments: ["agents", "phone"], phoneAddress: at},
});
const {url, dir} = /** @type {NonNullable<typeof server>} */ (server ?? {});

/** A console on the computer, which the tests share. */
const computer = skip ? undefined : await open(url);

/** The dialog that pairs phones, on the computer. */
async function phones() {
    const c = /** @type {import("./harness.js").Console} */ (computer);
    if (!await c.page.locator(".phones").count()) {
        await c.press("Control+Shift+P");
        await c.page.locator("rag-picker .choice", {hasText: "Phones"}).click();
    }
    return c.page.locator(".phones");
}

/**
 * A phone, paired by the link in the QR code.
 * @param {"iPhone 15" | "Pixel 7"} device
 * @param {"light" | "dark"} [colorScheme]
 */
async function pair(device, colorScheme = "light") {
    const {defaultBrowserType, ...options} = /** @type {typeof import("playwright")} */ (playwright).devices[device];
    const context = await newContext({...options, colorScheme});
    after(() => context.close());
    const page = await newPage(context);
    page.setDefaultTimeout(8000);
    const dialog = await phones();
    await dialog.locator(".typed").waitFor();
    const link = /** @type {string} */ (await dialog.locator(".typed").getAttribute("title"));
    await page.goto(link);
    await page.locator("rag-sessions h1").waitFor();
    await dialog.getByRole("status").filter({hasText: "Paired"}).waitFor();
    await dialog.getByRole("button", {name: "Close"}).click();
    return new Phone(page, link);
}

class Phone {
    /** @param {import("playwright").Page} page @param {string} link */
    constructor(page, link) {
        this.page = page;
        this.link = link;
        this.prompt = page.locator(".current .cm-content");
        this.view = page.locator("rag-console");
        this.last = page.locator(".command").last();
        this.answers = page.locator(".answers button");
        this.sheet = page.locator("dialog.sheet");
        this.title = page.locator("rag-session .title");
    }

    /** Opens a session from the list. @param {string} text in its row */
    async open(text) {
        await this.page.locator(".session", {hasText: text}).first().tap();
        await this.prompt.waitFor();
    }

    /** Runs a command by the keyboard's Go. @param {string} command */
    async run(command) {
        await this.prompt.tap();
        await this.page.keyboard.type(command);
        await this.page.keyboard.press("Enter");
    }

    /** Empties the prompt. */
    clear() {
        return this.view.evaluate((/** @type {any} */ el) => el.prompt.dispatch({changes: {from: 0, to: el.prompt.state.doc.length}}));
    }

    /** @param {string} name */
    key(name) {
        return this.page.locator("rag-keys").getByRole("button", {name, exact: true}).tap();
    }

    /** @param {string} text */
    async says(text) {
        await this.last.locator(".cell.stdout", {hasText: text}).waitFor();
    }

    /** @param {string} name */
    async shot(name) {
        if (process.env.SHOTS) {
            await this.page.waitForTimeout(400);
            await this.page.screenshot({path: join(process.env.SHOTS, `${name}.png`)});
        }
    }
}

/** What to run so as to have a program that asks, and then says what it got. @param {string} name @param {string} text */
function script(name, text) {
    const file = join(dir, name);
    writeFileSync(file, text, {mode: 0o755});
    return `./${name}`;
}

test("turned off, no phones", {skip}, async () => {
    const plain = await startServer({args: ["-phone_addr", "127.0.0.1:0"]});
    const c = await open(plain.url);
    await c.press("Control+Shift+P");
    await c.page.locator("rag-picker .choice", {hasText: "New window"}).waitFor();
    assert.equal(await c.page.locator("rag-picker .choice", {hasText: "Phones"}).count(), 0);
    const token = new URLSearchParams(new URL(plain.url).hash.slice(1)).get("token");
    const code = await fetch(new URL(`/pair?token=${token}`, plain.url), {method: "POST"});
    assert.equal(code.status, 409);
    assert.match(await code.text(), /turned off in Settings/);
    // Turned on, it needs an address.
    await c.page.evaluate(async () => (await import(/** @type {any} */ ("/src/settings-file.js"))).changeSettings({experiments: ["phone"]}));
    await c.page.keyboard.press("Escape");
    await c.press("Control+Shift+P");
    await c.page.locator("rag-picker .choice", {hasText: "Phones"}).click();
    await c.page.locator(".phones", {hasText: "Tailscale"}).getByRole("button", {name: "Set the address"}).waitFor();
    assert.equal(await c.page.locator(".phones .code").count(), 0);
});

test("pairing: once, by a link or by its code, till it's removed", {skip}, async () => {
    const c = /** @type {import("./harness.js").Console} */ (computer);
    const phone = await pair("iPhone 15");
    assert.equal(new URL(phone.page.url()).hash, "", "the code is out of the address");
    assert.deepEqual(await phone.page.evaluate(() => document.cookie), "", "the key can't be read");

    // The link is used up.
    const context = await newContext({...playwright?.devices["Pixel 7"]});
    const other = await newPage(context);
    await other.goto(phone.link);
    await other.getByRole("alert").filter({hasText: "expired"}).waitFor();
    const dialog = await phones();
    const code = await dialog.locator(".typed").innerText();
    if (process.env.SHOTS) {
        await c.page.setViewportSize({width: 800, height: 700});
        await c.shot("computer-pairing");
        await c.page.setViewportSize({width: 800, height: 500});
    }
    await other.getByLabel("Code").fill("nonsense");
    await other.getByRole("button", {name: "Pair"}).tap();
    await other.getByRole("alert").filter({hasText: "isn't the code"}).waitFor();
    if (process.env.SHOTS) await other.screenshot({path: join(process.env.SHOTS, "android-pairing.png")});
    await other.getByLabel("Code").fill(code.toLowerCase());
    await other.getByRole("button", {name: "Pair"}).tap();
    await other.locator("rag-sessions h1").waitFor();

    // Removed: at once, even in a session.
    await phone.open("bash");
    await dialog.getByRole("button", {name: "Remove iPhone"}).click();
    await phone.page.locator("rag-pair").waitFor();
    assert.equal(await other.locator("rag-sessions").count(), 1);
    await dialog.getByRole("button", {name: "Remove Android"}).click();
    await other.locator("rag-pair").waitFor();
    await dialog.locator(".phone").first().waitFor({state: "detached"});
    await dialog.getByRole("button", {name: "Close"}).click();
    await context.close();
});

test("the sessions: those that wait first; and one, by touch", {skip}, async () => {
    const c = /** @type {import("./harness.js").Console} */ (computer);
    const asks = script("deploy.sh", 'echo "Building…"; read -p "Deploy to production? [y/N] " a; echo "got <$a>"; read -s -p "Password: " p; echo; echo "secret <$p>"; read -p "Name: " n; echo "name <$n>"');
    await c.run("echo hello from the computer");
    const waiting = await open(url), running = await open(url);
    await waiting.start(asks);
    await running.start("echo compiling; sleep 1000");
    await waiting.page.locator(".cell.current", {hasText: "Deploy"}).waitFor();

    const phone = await pair("iPhone 15");
    const {page} = phone;
    await page.locator(".waiting .session").waitFor();
    assert.deepEqual(await page.locator("rag-sessions h2").allInnerTexts(), ["Waiting for you", "Running", "At the prompt"]);
    assert.match(await page.locator(".waiting .session").innerText(), /deploy\.sh[^]*Deploy to production\? \[y\/N\]/);
    await phone.shot("iphone-sessions");

    // Looking at it takes neither its size nor the keyboard.
    const size = () => running.page.evaluate(() => document.querySelector("rag-console")?.session.active);
    await phone.open("deploy.sh");
    assert.equal(await waiting.eval((el) => el.session.active), true, "the computer's is still the active client");
    assert.equal(await page.evaluate(() => document.activeElement?.tagName), "BODY");
    assert.equal(await size(), true);
    assert.deepEqual(await phone.answers.allInnerTexts(), ["y", "N"]);
    await phone.shot("iphone-answers");
    await phone.answers.first().tap();
    await phone.says("got <y>");
    assert.equal(await waiting.eval((el) => el.session.active), false, "now it's the phone");

    // With echo off, in a field for it.
    const secret = page.locator(".secret-input");
    await secret.waitFor();
    assert.equal(await secret.getAttribute("type"), "password");
    await phone.shot("iphone-password");
    await secret.tap();
    await page.keyboard.type("hunter2");
    await phone.key("Enter");
    await phone.says("secret <hunter2>");
    await page.locator(".cell.current", {hasText: "Name:"}).waitFor();
    assert.equal(await phone.answers.count(), 0);
    await phone.run("Ann");
    await phone.says("name <Ann>");

    // Back, by the button and as the phone has it.
    await page.getByRole("button", {name: "Sessions"}).tap();
    await page.locator("rag-sessions").waitFor();
    await phone.open("sleep 1000");
    await phone.title.filter({hasText: "sleep 1000"}).waitFor();
    await phone.shot("iphone-running");
    await page.getByRole("button", {name: "Stop"}).tap();
    await running.idle();
    await page.goBack();
    await page.locator("rag-sessions").waitFor();
    // Which leaves it as it is.
    await running.run("echo still here");
    assert.equal(await running.output(), "still here");
    await waiting.page.context().close();
    await running.page.context().close();
});

test("running a command; its menu; and the keys", {skip}, async () => {
    const phone = await pair("Pixel 7");
    const {page} = phone;
    await page.getByRole("link", {name: "New session"}).tap();
    await phone.prompt.waitFor();
    await page.waitForFunction(() => location.hash.startsWith("#session="));
    await phone.run("seq 3");
    await phone.says("3");
    await phone.last.locator(".cell.input").tap();
    await phone.sheet.waitFor();
    await phone.shot("android-menu");
    await phone.sheet.getByRole("button", {name: "Copy output"}).tap();
    await page.locator("rag-toast", {hasText: "Copied the output"}).waitFor();
    assert.equal((await page.evaluate(() => navigator.clipboard.readText())).trim(), "1\n2\n3");
    await phone.last.locator(".cell.input").tap();
    await phone.sheet.getByRole("button", {name: "Copy command"}).tap();
    await page.waitForFunction(async () => await navigator.clipboard.readText() === "seq 3");
    await phone.last.locator(".cell.input").tap();
    await phone.sheet.getByRole("button", {name: "Run again"}).tap();
    await page.waitForFunction(() => document.querySelectorAll("rag-console .command").length === 2);
    await phone.says("3");
    await phone.last.locator(".cell.input").tap();
    await phone.sheet.getByRole("button", {name: "Edit in prompt"}).tap();
    assert.equal(await phone.prompt.innerText(), "seq 3");
    await phone.clear();
    // A tap outside of a sheet closes it.
    await phone.last.locator(".cell.input").tap();
    await phone.sheet.waitFor();
    await page.touchscreen.tap(100, 60);
    await phone.sheet.waitFor({state: "detached"});

    // The keys: history, completion, and Ctrl-C to what runs.
    await phone.prompt.tap();
    await phone.key("Up");
    assert.equal(await phone.prompt.innerText(), "seq 3");
    await phone.key("Down");
    await page.keyboard.type("cd /usr/loc");
    await phone.key("tab");
    await page.waitForFunction(() => document.querySelector(".current .cm-content")?.textContent?.startsWith("cd /usr/local"));
    await phone.clear();
    await phone.run("sleep 1000");
    await page.getByRole("button", {name: "Stop"}).waitFor();
    await phone.key("ctrl");
    await phone.shot("android-ctrl");
    await phone.key("Ctrl-C");
    await page.getByRole("button", {name: "Stop"}).waitFor({state: "detached"});
    assert.match(await phone.last.innerText(), /interrupted/);

    // To a program that reads keys, each as it's typed, though the keyboard
    // composes words.
    await phone.run(script("keys.sh", 'while read -rsn1 k; do printf "<%q>" "$k"; done'));
    await page.locator(".raw-input").waitFor({state: "attached"});
    await page.locator(".raw-input").evaluate((el) => /** @type {HTMLElement} */ (el).focus());
    await phone.key("esc");
    await phone.says(String.raw`<$'\E'>`);
    const cdp = await page.context().newCDPSession(page);
    for (const text of ["t", "te", "teh", "the"]) await cdp.send("Input.imeSetComposition", {text, selectionStart: text.length, selectionEnd: text.length});
    await phone.says(String.raw`<t><e><h><$'\177'><$'\177'><h><e>`);
    await cdp.send("Input.insertText", {text: "the "});
    await phone.says(String.raw`<h><e><''>`);
    assert.doesNotMatch(await phone.last.innerText(), /<t>[^]*<t>/, "nothing twice");
    await phone.key("ctrl");
    await phone.key("Ctrl-C");
    await page.getByRole("button", {name: "Stop"}).waitFor({state: "detached"});

    // Its shell's exit goes back to the list, unless there's a reason to show.
    await phone.run("exit 0");
    await page.locator("rag-sessions").waitFor();
    await page.getByRole("link", {name: "New session"}).tap();
    await phone.run("exit 3");
    await page.locator("rag-console", {hasText: "exited"}).waitFor();
    await phone.shot("android-exited");
});

test("scrolling, as output comes", {skip}, async () => {
    const phone = await pair("Pixel 7");
    const {page, view} = phone;
    await page.getByRole("link", {name: "New session"}).tap();
    await phone.run("seq 200; for i in $(seq 1000); do echo more $i; sleep 0.05; done");
    await phone.says("more 5");
    const at = () => view.evaluate((/** @type {any} */ el) => {
        const cells = el.querySelector(".cells");
        return {top: cells.scrollTop, below: cells.scrollHeight - cells.clientHeight - cells.scrollTop};
    });
    const from = await at();
    assert.ok(from.below < 40, `it follows the output: ${from.below} from the end`);
    const cdp = await page.context().newCDPSession(page);
    const swipe = async (/** @type {number} */ from, /** @type {number} */ to) => {
        await cdp.send("Input.dispatchTouchEvent", {type: "touchStart", touchPoints: [{x: 200, y: from}]});
        for (let i = 1; i <= 20; i++) await cdp.send("Input.dispatchTouchEvent", {type: "touchMove", touchPoints: [{x: 200, y: from + (to - from) * i / 20}]});
        await cdp.send("Input.dispatchTouchEvent", {type: "touchEnd", touchPoints: []});
    };
    await swipe(200, 650);
    let {top, below} = await at();
    for (let was = NaN; was !== top; {top, below} = await at()) { // it glides
        was = top;
        await page.waitForTimeout(150);
    }
    assert.ok(below > 200, `scrolled up, to ${below} from the end`);
    await page.waitForTimeout(500);
    assert.equal((await at()).top, top, "and there it stays");
    // As many swipes as it takes to reach the end, which moves on as output comes. Being near it
    // isn't enough: the view only follows from the very end, and otherwise soon falls behind.
    const follows = async () => {
        await page.waitForTimeout(500);
        return (await at()).below < 40;
    };
    let following = false;
    for (let i = 0; i < 15 && !following; i++) {
        await swipe(650, 150);
        following = await follows();
    }
    assert.ok(following && await follows(), "back at the end, it follows it again");
    await page.locator("rag-session > header .stop").tap();
});

test("an agent's conversation: what it asks is answered there", {skip}, async () => {
    const w = await openWindow(url);
    await w.menu("New agent tab");
    const desk = w.page.locator("rag-agent");
    await desk.getByLabel("Mode", {exact: true}).waitFor();
    await desk.getByLabel("Ask the agent").fill("Fix this");
    await desk.getByLabel("Ask the agent").press("Enter");
    await desk.locator(".asks").waitFor();

    const phone = await pair("iPhone 15");
    const {page} = phone;
    const row = page.locator(".waiting .session.agent");
    await row.waitFor();
    assert.match(await row.innerText(), /Fix this[^]*git push origin fix-expiry/);
    await phone.shot("iphone-sessions-agent");
    await row.tap();
    const asks = page.locator("rag-agent .asks");
    await asks.waitFor();
    assert.equal(await page.evaluate(() => document.activeElement?.tagName), "BODY");
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "nothing is wider than the screen");
    await page.waitForTimeout(300);
    await phone.shot("iphone-agent");
    await asks.getByRole("button", {name: "Allow", exact: true}).tap();
    await desk.locator(".turn.running").waitFor({state: "detached"});
    await page.locator("rag-agent .turn.running").waitFor({state: "detached"});

    // What a tab has beside it is over it here.
    await page.locator("rag-agent .edited button").last().tap();
    const over = page.locator("dialog.over");
    await over.locator("rag-edits").waitFor();
    await phone.shot("iphone-changes");
    await over.getByRole("button", {name: "Back"}).tap();
    await over.waitFor({state: "detached"});

    // Asked from the phone, which goes, and it goes on; and it's there again.
    await page.getByLabel("Ask the agent").tap();
    await page.keyboard.type("Hello there");
    await page.keyboard.press("Enter");
    await desk.locator(".turn .question", {hasText: "Hello there"}).waitFor();
    await desk.locator(".turn.running").waitFor({state: "detached"});
    const turns = await page.locator("rag-agent .turn").count();
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await page.locator("rag-conversation .detail", {hasText: "Fake"}).waitFor();
    assert.equal(await page.locator("rag-agent .turn").count(), turns, "nothing twice");
    await page.getByRole("button", {name: "Sessions"}).tap();
    await page.locator("rag-sessions .session.agent").waitFor();
    assert.equal(await desk.locator(".turn").count(), turns);
    assert.equal(await desk.locator(".problem").count(), 0);

    await w.page.context().close();
});

test("it connects again by itself, once the phone wakes", {skip}, async () => {
    const phone = await pair("iPhone 15", "dark");
    const {page} = phone;
    const c = /** @type {import("./harness.js").Console} */ (computer);
    await c.run("echo before");
    const id = await c.id();
    // A connection that's dead, without the browser knowing: nothing gets through.
    await page.evaluate(() => {
        const {send} = WebSocket.prototype;
        window.dead = [];
        WebSocket.prototype.send = function (data) {
            if (!window.dead.includes(this)) send.call(this, data);
        };
        window.WebSocket = class extends WebSocket {
            constructor(url) {
                super(url);
                window.opened = this;
            }
        };
    });
    await page.locator(`.session[href="#session=${id}"]`).tap();
    await phone.says("before");
    await phone.shot("iphone-dark");
    await page.evaluate(() => {
        window.dead.push(window.opened);
        window.opened.onmessage = null;
    });
    await c.run("echo while it slept");
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await phone.says("while it slept");
    await phone.run("echo awake");
    await phone.says("awake");
    await c.when((el) => el.session.commandList.at(-1).input === "echo awake");

    // The app stops, and is back later: the list says so, and why.
    await page.getByRole("button", {name: "Sessions"}).tap();
    await page.context().setOffline(true);
    await page.getByRole("status").filter({hasText: "can't be reached"}).waitFor();
    await page.context().setOffline(false);
    await page.getByRole("status").waitFor({state: "detached"});
    assert.ok(readFileSync(join(/** @type {any} */ (server).env.XDG_CONFIG_HOME, "raggedy-console", "phones.json"), "utf8").includes("iPhone"));
});
