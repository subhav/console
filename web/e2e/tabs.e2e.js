// The app's window: its tabs, and what's in front.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, startApp, open, openWindow, windowOf, sessions, skip} from "./harness.js";

test("tabs", {skip}, async (t) => {
    const {url, env} = await startApp();
    const w = await openWindow(url);
    const {page} = w;
    const press = (k) => page.keyboard.press(k);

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
        await page.waitForFunction(() => document.title === "one - bash - Raggedy Console");
    });

    await t.test("says what a command behind does, and how it ended", async () => {
        await press("Control+2");
        await w.start("sleep 1; false");
        await page.locator("rag-tabbar .tab:nth-child(2) .state.busy").waitFor();
        await press("Control+1");
        await page.locator("rag-tabbar .tab:nth-child(2) .state.failed").waitFor();
        await press("Control+2");
        await page.locator("rag-tabbar .state.failed").waitFor({state: "detached"});
    });

    await t.test("and what a program says it's doing", async () => {
        const state = (s) => page.locator(`rag-tabbar .tab:nth-child(2) .state.${s}`).waitFor();
        await w.start("stty -echo raw; say() { printf '\\e]7501;state=%s\\e\\\\' $1; head -c1 >/dev/null; }; say idle; say working; say blocked; say done; stty sane");
        await page.waitForSelector(".tab-page:not(.behind) .raw-input");
        await page.keyboard.type("x");
        await state("busy");
        await page.keyboard.type("x");
        await state("asking");
        await page.keyboard.type("x");
        await page.locator("rag-tabbar .state.asking").waitFor({state: "detached"}); // it's in sight
        await page.keyboard.type("x");
        await w.idle();
        await w.start("sleep .5; printf '\\e]7501;state=error\\e\\\\'; sleep 3");
        await press("Control+1");
        await state("failed");
        await press("Control+2");
        await w.idle();
        await w.run("true");
    });

    await t.test("a program reading keys keeps a terminal's, but not Ctrl-Tab", async () => {
        await w.start("read -rsn1 k; printf %q \"$k\"");
        await page.waitForSelector(".tab-page:not(.behind) .raw-input");
        await press("Control+Tab");
        await w.shows(1);
        await press("Control+Shift+Tab");
        await press("Control+Shift+Digit1");
        await w.shows(1);
        await press("Control+Shift+Digit9");
        await press("Control+t");
        await w.idle();
        assert.equal(await w.output(), "$'\\024'");
        assert.equal(await w.tabs.count(), 2);
    });

    await t.test("are dragged to reorder them, and out into a window", async () => {
        const box = (n) => w.tabs.nth(n).boundingBox();
        let b = await box(1);
        await w.drag([b.x + 30, b.y + 15], [b.x - b.width + 20, b.y + 15]);
        await w.labeled(["two - bash", "one - bash"]);
        const id = await w.id();
        await press("Control+t");
        await w.idle();
        b = await box(0);
        await w.drag([b.x + 30, b.y + 15], [b.x + 60, b.y + 200]);
        await w.labeled(["one - bash", "two - bash"]);
        // The window whose tabs are there takes it, or a new one.
        const carried = await w.carried();
        const {x, y, label, place, out} = carried.at(-1);
        assert.deepEqual([x, y, label, out], [Math.round(b.x + 60), Math.round(b.y + 200), "two - bash", true]);
        assert.deepEqual(carried.map((c) => c.n), carried.map((_, i) => i + 1), "numbered");
        assert.deepEqual(carried.filter((c) => c.dropped), [carried.at(-1)]);
        assert.equal(new URLSearchParams(place).get("session"), id);
        const n = await w.tabs.count();
        await w.tell("take", place);
        await w.idle();
        assert.equal(await w.id(), id);
        assert.equal(await w.tabs.count(), n + 1);
        await press("Control+w");
        await w.labeled(["one - bash", "two - bash"]);
    });

    await t.test("are put aside, dropped on the sessions button", async () => {
        await press("Control+t");
        await w.idle();
        await w.run("echo aside");
        const id = await w.id();
        const n = await w.tabs.count(), before = (await w.carried()).length;
        const b = await w.tabs.nth(n - 1).boundingBox();
        const button = page.locator(".sessions:visible");
        const s = await button.boundingBox();
        await page.mouse.move(b.x + 30, b.y + 15);
        await page.mouse.down();
        await page.mouse.move(s.x + 5, s.y + 5, {steps: 4});
        await page.locator(".sessions.taking").waitFor();
        await page.mouse.move(s.x + 5, s.y + 15); // still
        await page.mouse.up();
        await w.labeled(["one - bash", "two - bash"]);
        await page.locator(".sessions.taking").waitFor({state: "detached"});
        await page.getByRole("button", {name: "Sessions, 1 detached"}).waitFor();
        assert.match(sessions(env).find((l) => l.startsWith(id)) ?? "", /detached/);
        assert.equal((await w.carried()).slice(before).some((c) => c.out), false, "not to a window");
        // The last one put aside is first in its list.
        await w.tabs.first().click({button: "right"});
        await page.getByRole("menuitem", {name: "New tab"}).click();
        await w.idle();
        await w.run("mkdir -p ~/later; cd ~/later");
        await page.locator("rag-tabbar .tab.front").click({button: "right"});
        await page.getByRole("menuitem", {name: "Detach session"}).click();
        await page.getByRole("button", {name: "Sessions, 2 detached"}).click();
        await w.sessions.filter({hasText: "later"}).waitFor();
        assert.equal(await w.sessions.locator(".text").first().innerText(), "later");
        await page.keyboard.press("Escape");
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
        const row = page.locator(".picker .choice", {hasText: "Switch to"});
        await row.click();
        await w.shows(1);
        const id = await page.locator(".tab-page.behind rag-console").evaluate((el) => el.session.id);
        await w.tell("show", id);
        await w.shows(2);
    });

    await t.test("the title bar's buttons ask the window", async () => {
        await page.getByRole("button", {name: "Minimize"}).click();
        await page.getByRole("button", {name: "Maximize"}).click();
        await w.tell("frame", {maximized: true});
        await page.getByRole("button", {name: "Restore"}).waitFor();
        assert.equal((await w.asked("m")).join(), "minimize,maximize");
    });
});

test("a browser's app window has tabs once there are two", {skip}, async () => {
    const {url} = await startApp();
    const w = await windowOf(await open(url));
    assert.equal(await w.page.locator("rag-tabbar").isVisible(), false);
    assert.equal(await w.page.locator("rag-status").count(), 0);
    await w.press("Control+t");
    await w.labeled(["project - bash", "project - bash"]);
    assert.equal(await w.page.locator("rag-tabbar").isVisible(), true);
    assert.equal(await w.page.locator(".window-buttons").count(), 0);
});

test("a pinch sizes the consoles' text, and nothing else", {skip}, async () => {
    const {url} = await startServer();
    const w = await openWindow(url);
    const {page} = w;
    await w.run("seq 1 500");
    const look = () => page.evaluate(() => {
        const cells = document.querySelector("rag-console .cells");
        return {
            text: getComputedStyle(document.querySelector(".cell.stdout")).fontSize,
            tabs: document.querySelector("rag-tabbar").getBoundingClientRect().height,
            scale: visualViewport?.scale,
            end: cells.scrollHeight - cells.scrollTop - cells.clientHeight,
        };
    });
    const before = await look();
    // As a browser says a pinch: many small ones, with Ctrl.
    const pinch = (deltaY) => page.evaluate((deltaY) => {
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
    await page.waitForFunction(() => getComputedStyle(document.querySelector(".cell.stdout")).fontSize === "19px");
    await page.waitForTimeout(200);
    assert.equal(await scale(), 1);
    assert.equal(await page.locator(".cell.input > .gutter svg").first().evaluate((el) => el.getBoundingClientRect().width), 15, "the icons are as much larger");
    const after = await look();
    assert.deepEqual([after.tabs, after.scale], [before.tabs, before.scale]);
    assert.ok(Math.abs(after.end - before.end) < 2, `the end stays in view: ${after.end}, from ${before.end}`);
    assert.ok(await cols() < wide * 0.75, "programs are told how much fits");
    // However large: the gutter is as much larger, too.
    for (const size of ["30px", "32px", "34px", "19px"]) {
        await page.evaluate((size) => document.documentElement.style.setProperty("--mono-size", size), size);
        await page.waitForTimeout(100);
        await w.run("printf '%*s' $(tput cols 2>/dev/tty) | tr ' ' x; echo; echo x");
        const [long, short] = await w.last.locator(".cell.stdout .line", {hasText: "x"})
            .evaluateAll((lines) => lines.map((el) => Math.round(el.getBoundingClientRect().height)));
        assert.equal(long, short, `a line as long as programs are told fits, at ${size}`);
    }
    // Scrolled up, what's in the middle stays there.
    await w.run("seq 1 3000");
    await page.locator(".cells").hover();
    await page.mouse.wheel(0, -20000);
    await page.waitForTimeout(500);
    const middle = () => page.evaluate(() => {
        const r = document.querySelector(".cells").getBoundingClientRect();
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
});

test("two fingers on a touchscreen do too, and one scrolls", {skip}, async () => {
    const {url} = await startServer();
    const w = await openWindow(url);
    const {page} = w;
    await w.run("seq 1 500");
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Emulation.setTouchEmulationEnabled", {enabled: true, maxTouchPoints: 5});
    const {width, height} = /** @type {{width: number, height: number}} */ (page.viewportSize());
    /** Fingers go from some places to others, together. @param {[number, number][]} from @param {[number, number][]} to */
    const touch = async (from, to) => {
        const at = (/** @type {number} */ part) => from.map(([x, y], id) => ({id, x: x + (to[id][0] - x) * part, y: y + (to[id][1] - y) * part}));
        for (let n = 1; n <= from.length; n++) await cdp.send("Input.dispatchTouchEvent", {type: "touchStart", touchPoints: at(0).slice(0, n)});
        for (let i = 1; i <= 20; i++) await cdp.send("Input.dispatchTouchEvent", {type: "touchMove", touchPoints: at(i / 20)});
        await cdp.send("Input.dispatchTouchEvent", {type: "touchEnd", touchPoints: []});
    };
    const look = () => page.evaluate(() => ({text: getComputedStyle(/** @type {Element} */ (document.querySelector(".cell.stdout"))).fontSize, scale: visualViewport?.scale}));
    const x = width / 2, y = height / 2;
    assert.deepEqual(await look(), {text: "13px", scale: 1});
    await touch([[x - 60, y], [x + 60, y]], [[x - 90, y], [x + 90, y]]);
    await page.waitForFunction(() => getComputedStyle(/** @type {Element} */ (document.querySelector(".cell.stdout"))).fontSize === "20px");
    assert.equal((await look()).scale, 1);
    // From anywhere: over the tabs, it's no other zoom.
    await touch([[x - 90, 15], [x + 90, 15]], [[x - 60, 15], [x + 60, 15]]);
    await page.waitForFunction(() => getComputedStyle(/** @type {Element} */ (document.querySelector(".cell.stdout"))).fontSize === "13px");
    assert.equal((await look()).scale, 1);
    const top = () => page.locator("rag-console .cells").evaluate((el) => el.scrollTop);
    const was = await top();
    await touch([[x, y - 100]], [[x, y + 100]]);
    await page.waitForTimeout(300);
    assert.ok(await top() < was - 100, `scrolled to ${await top()}, from ${was}`);
    assert.deepEqual(await look(), {text: "13px", scale: 1});
});

test("a middle click closes a tab, and pastes nothing", {skip}, async () => {
    const {url} = await startServer();
    const w = await openWindow(url);
    const {page} = w;
    const tabs = page.locator("rag-tabbar .tab");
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
    await w.start("sleep 0.5; seq 100; seq 100");
    await page.keyboard.press("Control+1");
    await w.shows(1);
    await page.waitForFunction(() => [...document.querySelectorAll("rag-console")].at(-1).session.commandList.at(-1)?.done);
    await page.keyboard.press("Control+2");
    await w.shows(2);
    await page.waitForFunction(() => {
        const e = document.querySelector(".tab-page:not(.behind) .cells");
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
});

// WebKitGTK's last move, as it's let go outside the window, is at the window's edge.
test("a tab is dropped where the pointer is let go, wherever it was last seen", {skip}, async () => {
    const {url} = await startApp();
    const w = await openWindow(url, "windows");
    const {page, tabs} = w;
    await w.idle();
    await page.keyboard.press("Control+t");
    await w.idle();
    const b = await tabs.nth(0).boundingBox();
    const y = Math.round(b.y + 15);
    await page.mouse.move(b.x + 30, y);
    await page.mouse.down();
    await page.mouse.move(b.x + 60, y);
    const x = await page.evaluate((y) => {
        const clientX = innerWidth + 400;
        dispatchEvent(new PointerEvent("pointerup", {pointerId: 1, clientX, clientY: y}));
        return clientX;
    }, y);
    await tabs.nth(1).waitFor({state: "detached"});
    const {dropped, ...at} = (await w.carried()).at(-1);
    assert.deepEqual([dropped, at.x, at.y], [true, x, y]);
    await page.mouse.up();
});

test("tabs grow as they're opened, and hold still under the pointer as they're closed", {skip}, async () => {
    const {url} = await startApp();
    const w = await openWindow(url, "gnome");
    const {page} = w;
    await w.idle();
    const row = () => page.locator("rag-strip .tab").evaluateAll((els) => els.map((el) => Math.round(el.getBoundingClientRect().width)));
    const settled = () => page.waitForFunction(() => !document.querySelector("rag-tabbar").getAnimations({subtree: true}).some((a) => a.timeline === document.timeline));
    /** The row as it is halfway: held there, as a test can't be quick enough. */
    const halfway = async (act) => {
        await act();
        await page.waitForFunction(() => document.querySelector("rag-strip").getAnimations({subtree: true}).some((a) => !a.transitionProperty && a.timeline === document.timeline), null, {polling: 5});
        const move = (time) => page.evaluate((time) => {
            for (const a of document.querySelector("rag-strip").getAnimations({subtree: true})) if (!a.transitionProperty && a.timeline === document.timeline) time ? (a.pause(), a.currentTime = time) : a.play();
        }, time);
        await move(60);
        const widths = await row();
        await move(0);
        await settled();
        return widths;
    };
    await page.keyboard.press("Control+t");
    await settled();
    await w.idle();
    const [two] = await row();
    const opening = await halfway(() => page.keyboard.press("Control+t"));
    const [three] = await row();
    assert.equal(opening.length, 3);
    assert.ok(opening[2] > 0 && opening[2] < three && opening[0] < two && opening[0] > three, `${opening} between ${two} and ${three}`);
    await w.idle();
    // The first, by its button: the next one's is then where that was.
    const first = page.locator("rag-strip .tab").first();
    const close = await first.locator(".close").boundingBox();
    await page.mouse.move(close.x + close.width / 2, close.y + close.height / 2);
    await page.waitForFunction(() => getComputedStyle(document.querySelector("rag-strip .tab .close")).opacity === "1");
    const closing = await halfway(() => page.mouse.down().then(() => page.mouse.up()));
    assert.equal(closing.length, 3, "still there, on its way out");
    assert.ok(closing[0] < three && closing[1] === three, String(closing));
    assert.deepEqual(await row(), [three, three]);
    assert.ok(Math.abs((await first.locator(".close").boundingBox()).x - close.x) < 0.1);
    // Away from there, they fill the strip again.
    await page.mouse.move(300, 300);
    await page.waitForFunction((two) => Math.abs(document.querySelector("rag-strip .tab").getBoundingClientRect().width - two) < 1, two);
    // With motion reduced, it's all at once.
    await settled();
    await page.emulateMedia({reducedMotion: "reduce"});
    await page.keyboard.press("Control+t");
    await page.waitForFunction(() => document.querySelectorAll("rag-strip .tab").length === 3);
    assert.deepEqual(await row(), [three, three, three]);
});

test("a tab partly outside the window is the app's to draw, once it has a picture", {skip}, async () => {
    const {url} = await startApp();
    const w = await openWindow(url, "windows");
    const {page, tabs} = w;
    await w.idle();
    await page.keyboard.press("Control+t");
    await w.idle();
    const {width} = page.viewportSize();
    const b = await tabs.nth(0).boundingBox();
    await page.mouse.move(b.x + 30, b.y + 15);
    await page.mouse.down();
    await page.mouse.move(b.x + 40, b.y + 15);
    await w.asks("picture:");
    const {n, png, x, y} = JSON.parse((await w.asked("picture:"))[0].slice("picture:".length));
    const [wide, high] = await page.evaluate(async (png) => {
        const image = new Image();
        image.src = `data:image/png;base64,${png}`;
        await image.decode();
        return [image.width, image.height];
    }, png);
    assert.ok(wide > 200 && high > b.height && x > 0 && x < wide && y > 0 && y < high, `${wide} by ${high}, held at ${x}, ${y}`);
    const gone = page.locator(".tab.gone");
    const apart = async () => (await w.carried()).at(-1).apart;
    await page.mouse.move(width - 20, 200);
    assert.equal(await apart(), false, "not yet: it has no picture");
    await w.tell("pictured", n);
    await page.mouse.move(width - 20, 210);
    assert.equal(await apart(), true);
    await gone.waitFor({state: "attached"});
    // All of it is inside again.
    await page.mouse.move(300, 200);
    assert.equal(await apart(), false);
    assert.equal(await gone.count(), 0);
    await page.mouse.up();
});

test("a tab out of the strip is dragged by the app, where that does it", {skip}, async () => {
    const {url} = await startApp();
    const w = await openWindow(url, "gnome", true);
    const {page, tabs} = w;
    await w.idle();
    for (let i = 0; i < 2; i++) {
        await page.keyboard.press("Control+t");
        await w.idle();
    }
    const label = (/** @type {number} */ i) => tabs.nth(i).evaluate((el) => el.closest("rag-strip").tabs.map((t) => t.session.id));
    const [a, b, c] = await label(0);
    const last = async () => (await w.carried()).at(-1);
    let n = 0;
    /** Drags the last tab out, till the app has it. */
    const out = async () => {
        await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== "running" || a.timeline !== document.timeline));
        const at = await tabs.last().boundingBox();
        await page.mouse.move(at.x + 30, at.y + 10);
        await page.mouse.down();
        await page.mouse.move(at.x + 40, at.y + 10);
        await page.waitForFunction((n) => window.asked.filter((m) => m.startsWith("picture:")).length > n, n);
        const picture = JSON.parse((await w.asked("picture:")).at(-1).slice("picture:".length));
        n++;
        assert.equal(picture.scale, await page.evaluate(() => devicePixelRatio));
        await w.tell("pictured", picture.n);
        await page.mouse.move(300, 300);
        assert.equal((await last()).apart, false, "the page brings it to the pointer");
        await page.waitForFunction(() => window.asked.findLast((m) => m.startsWith("carry:")).includes('"apart":true')); // though all of it is inside
        await w.tell("dragged", null);
        await page.mouse.up(); // which the app has seen to: it isn't let go
        await page.locator(".tab.gone").waitFor({state: "attached"});
        return at;
    };
    const {y} = await out();
    assert.equal((await last()).dropped, false);
    // Back in the strip, before the others, it's the page's to draw.
    await w.tell("dragged", {x: 60, y: y + 10, end: ""});
    const [from, to] = await page.waitForFunction(() => {
        const all = document.querySelector(".tab.dragged")?.getAnimations() ?? [];
        return all.map((a) => /** @type {KeyframeEffect} */ (a.effect).getKeyframes().map((k) => parseFloat(String(k.width)))).find(([width]) => width);
    }).then((h) => h.jsonValue());
    assert.ok(from === 200 && to > from, `it grows into its place: ${from} to ${to}`);
    await page.waitForFunction(() => !window.asked.findLast((m) => m.startsWith("carry:")).includes('"out"'));
    assert.equal(await page.locator(".tab.gone").count(), 0);
    await w.tell("dragged", {x: 60, y: y + 10, end: "dropped"});
    assert.deepEqual(await label(0), [c, a, b]);
    // Called off, it's where it was; let go elsewhere, that's for the app.
    await out();
    await w.tell("dragged", {x: -10000, y: -10000, end: "canceled"});
    assert.deepEqual(await label(0), [c, a, b]);
    assert.equal((await last()).out, undefined);
    await out();
    await w.tell("dragged", {x: 1500, y: 40, end: "dropped"});
    assert.deepEqual(await label(0), [c, a]);
    const {dropped, x, place} = await last();
    assert.deepEqual([dropped, x, place.includes(b)], [true, 1500, true]);
});

test("the app copies, where the page may not", {skip}, async () => {
    const {url} = await startApp();
    const w = await openWindow(url, "gnome", true);
    await w.idle();
    await w.run("echo some words");
    await w.last.click({position: {x: 400, y: 5}});
    await w.page.keyboard.press("Control+Shift+c");
    await w.asks("copy:");
    assert.deepEqual(await w.asked("copy:"), ["copy:$ echo some words\nsome words\n"]);
    await w.page.getByText("Copied the command and its output").waitFor();
});

test("a tab of another window's is shown where it would be", {skip}, async () => {
    const {url} = await startApp();
    for (const platform of ["windows", "gnome", "mac"]) {
        const w = await openWindow(url, platform);
        const {page, tabs} = w;
        await w.idle();
        await w.run("mkdir -p ~/here; cd ~/here");
        const place = `session=${await w.id()}`;
        const {width} = page.viewportSize();
        const guest = page.locator("rag-strip .guest");
        // Another host's would get a window.
        await w.tell("offer", {x: 5, y: 20, held: {x: 30, y: 10}, label: "it - bash", place: "to=elsewhere"});
        assert.equal(await guest.count(), 0);
        // Beside the only one, and then before it.
        await w.tell("offer", {x: width, y: 20, held: {x: 30, y: 10}, label: "it - bash", place});
        await guest.waitFor();
        const at = () => page.waitForFunction(() => {
            const [own, it] = [...document.querySelectorAll("rag-strip .tab")].map((el) => el.getBoundingClientRect());
            if (Math.abs(own.width - it.width) > 2) return false;
            return it.left >= own.right - 1 ? "after" : it.right <= own.left + 1 ? "before" : false;
        }, null, {timeout: 3000}).then((h) => h.jsonValue());
        assert.equal(await at(), "after", platform);
        await w.tell("offer", {x: 0, y: 20, held: {x: 30, y: 10}, label: "it - bash", place});
        await page.waitForFunction(() => {
            const [own, it] = [...document.querySelectorAll("rag-strip .tab")].map((el) => el.getBoundingClientRect());
            return it.right <= own.left + 1;
        }, null, {timeout: 3000});
        assert.equal(await page.evaluate(() => document.querySelector("rag-strip").getBoundingClientRect().left >= 0), true, "not scrolled to it, on its way");
        // Gone on, there's nothing left of it.
        await w.tell("offer", null);
        await guest.waitFor({state: "detached"});
        assert.equal(await tabs.count(), 1);
        assert.equal(await page.locator("rag-tabbar.alone").count(), 1);
        // Taken, it's where it was shown.
        await w.tell("offer", {x: 0, y: 20, held: {x: 30, y: 10}, label: "it - bash", place});
        await w.tell("take", place);
        await page.waitForFunction(() => document.querySelectorAll("rag-strip .tab:not(.guest)").length === 2);
        assert.equal(await guest.count(), 0);
        assert.equal(await tabs.nth(0).getAttribute("aria-selected"), "true", platform);
        await page.close();
    }
});

test("a tab is dragged along the others, and the drag is called off if one goes", {skip}, async () => {
    const {url} = await startApp();
    const w = await openWindow(url);
    const {page, tabs} = w;
    for (const name of ["a", "b", "c"]) {
        if (name !== "a") await page.keyboard.press("Control+t");
        await w.idle();
        await w.run(`mkdir -p ~/${name} && cd ~/${name}`);
    }
    const folders = () => tabs.locator(".label").evaluateAll((all) => all.map((e) => e.textContent?.split(" ")[0]));
    /** Presses a tab, and moves by a tab's width. */
    const pull = async (n) => {
        const {x, y, width, height} = await tabs.nth(n).boundingBox();
        await page.mouse.move(x + 40, y + height / 2);
        await page.mouse.down();
        await page.mouse.move(x + 40 + width, y + height / 2, {steps: 4});
    };
    await pull(0);
    assert.deepEqual(await folders(), ["a", "b", "c"]);
    await page.mouse.up();
    assert.deepEqual(await folders(), ["b", "a", "c"]);
    // Out of the row, the others close up; back in it, they part.
    const apart = (yes) => page.waitForFunction((yes) => {
        const [b, a, c] = [...document.querySelectorAll("rag-strip .tab")].map((el) => el.getBoundingClientRect());
        return Math.abs(c.left - b.right - (yes ? a.width : 0)) < 1;
    }, yes, {timeout: 3000});
    await pull(1);
    await page.mouse.move(300, 200);
    await apart(false);
    await page.mouse.move(300, 210);
    const held = await tabs.nth(1).boundingBox();
    assert.ok(held.x < 300 && held.x + held.width > 300 && held.y < 210 && held.y + held.height > 210, "it's under the pointer");
    const {x, y} = await tabs.nth(0).boundingBox();
    await page.mouse.move(x + 200, y + 10);
    await apart(true);
    await page.mouse.up();
    assert.deepEqual(await folders(), ["b", "a", "c"]);
    // It's in front, and its shell exits as it's held.
    await w.start("sleep 1; exit");
    await pull(1);
    await tabs.nth(2).waitFor({state: "detached"});
    assert.equal(await page.locator(".strip.dragging").count(), 0);
    await page.mouse.up();
    assert.deepEqual(await folders(), ["b", "c"]);
});

test("many tabs: narrow ones keep their names, and the rest are scrolled to", {skip}, async () => {
    const {url} = await startApp();
    for (const platform of ["windows", "gnome", "mac"]) {
        const {page, tabs} = await openWindow(url, platform);
        await page.setViewportSize({width: 700, height: 300});
        const newTab = platform === "mac" ? "Meta+t" : "Control+t";
        const strip = page.locator("rag-strip");
        /** How far in it fades at each end, in px. */
        const fades = () => strip.evaluate((el) => ["--before", "--after"].map((end) => parseFloat(getComputedStyle(el).getPropertyValue(end))).join());
        const open = async (n) => {
            for (let i = await tabs.count() + 1; i <= n; i++) {
                await page.keyboard.press(newTab);
                await strip.locator(`.tab:nth-child(${i}).front .label`, {hasText: " - "}).waitFor();
            }
            await page.waitForFunction(() => !document.querySelector("rag-strip").getAnimations({subtree: true}).some((a) => a.effect.getKeyframes()[0].width));
        };
        await open(2);
        assert.equal(await tabs.first().locator(".close").evaluate((el) => getComputedStyle(el).display) !== "none", true, platform);
        await open(6);
        assert.equal(await tabs.first().locator(".close").isVisible(), false, platform);
        await tabs.last().hover();
        assert.equal(await tabs.last().locator(".close").isVisible(), true, platform);
        for (const tab of [tabs.first(), tabs.last()]) assert.ok((await tab.locator(".label").boundingBox()).width > 40, platform);
        assert.equal(await fades(), "0,0", platform);
        await open(14);
        assert.equal(await fades(), "24,0", platform);
        await page.mouse.wheel(0, -5000);
        await page.waitForFunction(() => getComputedStyle(document.querySelector("rag-strip")).getPropertyValue("--after") === "24px");
        assert.equal(await fades(), "0,24", platform);
        await page.close();
    }
});
