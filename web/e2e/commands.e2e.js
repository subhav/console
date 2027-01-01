// Running commands: output, errors, exit status, history, completion.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

test("commands", {skip}, async (t) => {
    const {url} = await startServer();
    const c = await open(url);

    await t.test("output and exit status", async () => {
        await c.run("echo hello");
        assert.equal(await c.output(), "hello");
        await c.run("(echo oops >&2; exit 3)");
        assert.match(await c.last.locator(".cell.stderr").innerText(), /oops/);
        assert.equal(await c.last.locator(".exit.failed").innerText(), "3");
        // Its icon is red; the output isn't marked.
        const gutter = (i) => c.page.locator(".command").nth(i).locator(".cell.input > .gutter")
            .evaluate((el) => getComputedStyle(el).color);
        const n = await c.page.locator(".command").count();
        assert.notEqual(await gutter(n - 1), await gutter(n - 2));
        assert.match(await c.last.getAttribute("class"), /\bfailed\b/);
    });

    await t.test("a long output is as tall while its scrollbar is dragged, though lines load", async () => {
        const c = await open(url);
        await c.run("seq 100000");
        const press = (/** @type {string} */ type) => c.page.locator(".cells").dispatchEvent(type);
        const at = (/** @type {number} */ top) => c.page.evaluate(async (top) => {
            const cells = /** @type {HTMLElement} */ (document.querySelector(".cells"));
            const was = cells.scrollHeight;
            cells.scrollTop = top * was;
            const put = cells.scrollTop;
            for (;;) {
                await new Promise((r) => setTimeout(r, 100));
                const line = document.elementFromPoint(100, 200)?.closest(".line");
                if (line) return {grew: cells.scrollHeight - was, moved: cells.scrollTop - put, line: Number(line.textContent)};
            }
        }, top);
        await press("pointerdown");
        // The last half is for the last lines, as tall as they are, and the
        // rest are squeezed into the first (MAX_CELL_HEIGHT).
        const px = await c.page.locator(".measure").evaluate((el) => el.getBoundingClientRect().height);
        const tail = 500000 / px;
        for (const [top, want] of [[0.75, 100000 - tail / 2], [0.25, (100000 - tail) / 2]]) {
            const {grew, moved, line} = await at(top);
            assert.deepEqual([grew, moved], [0, 0], `at ${top}`);
            assert.ok(Math.abs(line - want) < 3000, `at ${top}, line ${line}, not ${want}`);
        }
        await press("pointerup");
        assert.equal(await c.page.locator(".cells.held").count(), 0);

        // The wheel passes each line, though blocks above and below grow and
        // shrink as they load and go.
        const line = () => c.page.evaluate(() => Number(document.elementFromPoint(100, 200)?.closest(".line")?.textContent));
        for (const by of [-120, 120]) {
            const from = await line();
            await c.page.mouse.move(100, 200);
            for (let i = 0; i < 40; i++) {
                await c.page.mouse.wheel(0, by);
                await c.page.waitForTimeout(15);
            }
            await c.page.waitForTimeout(200);
            const passed = await line() - from;
            assert.ok(Math.abs(passed - 40 * by / px) < 3, `${passed} lines passed, by ${40 * by}px`);
        }
    });

    await t.test("a long output shows lines near the view, loading others as they're scrolled to", async () => {
        const seq = (n) => Array.from({length: n}, (_, i) => i + 1).join("\n");
        await c.run("printf 'x\\033[1;31m'; seq 15000"); // red from the start
        const blocks = c.last.locator(".cell.stdout .block");
        const loaded = c.last.locator(".cell.stdout .block:has(.line)");
        assert.equal(await blocks.count(), 75); // of 200 lines
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block:last-child .line:last-child")?.textContent === "15000");
        assert.ok(await loaded.count() < 20, `${await loaded.count()} loaded`);
        // Scrolled to, the first lines load, as they were; the last go.
        await blocks.first().scrollIntoViewIfNeeded();
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block")?.childElementCount);
        assert.equal(await blocks.first().locator(".line").first().innerText(), "x1");
        assert.equal(await blocks.first().locator(".line").count(), 200);
        const color = (span) => span.evaluate((el) => getComputedStyle(el).color);
        const red = await color(blocks.first().locator("span").first());
        await c.page.waitForFunction(() => !document.querySelector(".command:last-child .block:last-child")?.childElementCount);
        assert.ok(await loaded.count() < 20, `${await loaded.count()} loaded`);
        // Back at the end, the last are there again, as they were.
        await blocks.last().scrollIntoViewIfNeeded();
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block:last-child")?.childElementCount);
        assert.equal(await blocks.last().locator(".line").last().innerText(), "15000");
        assert.equal(await color(blocks.last().locator("span").last()), red);

        // A longer one isn't as tall as its lines would be: a page can be
        // only so tall (2^25 px in Chromium, which crashes trying on some
        // systems).
        await c.run("seq 300000");
        const height = await c.last.locator(".cell.stdout").evaluate((el) => el.getBoundingClientRect().height);
        // A million, by up to a tenth more before it's scaled again, and what's loaded.
        assert.ok(height < 1_200_000, `${height}px`);
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .group:last-child .block:last-child .line:last-child")?.textContent === "300000");

        // Copying copies all of it.
        await c.run("seq 12000");
        await c.press("Control+Shift+K");
        await c.press("Control+Shift+C");
        await c.page.waitForSelector("rag-toast");
        assert.equal(await c.page.evaluate(() => navigator.clipboard.readText()), `$ seq 12000\n${seq(12000)}\n`);
        await c.press("Escape");
    });

    await t.test("folding output loads what it brings into view", async () => {
        await c.run("seq 3000");
        await c.run("seq 3000");
        const [a, b] = [c.page.locator(".command").nth(-2), c.last];
        await a.locator(".cell.stdout .block").first().scrollIntoViewIfNeeded();
        await c.page.waitForFunction(() => !document.querySelector(".command:last-child .cell.stdout .block")?.childElementCount);
        // Nothing scrolls: the output after it moves up.
        // (Playwright's click would scroll: the gutter is far taller than the view.)
        await a.locator(".cell.stdout > .gutter").evaluate((el) => el.click());
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .cell.stdout .block")?.childElementCount);
        assert.equal(await b.locator(".cell.stdout .block .line").first().innerText(), "1");
    });

    await t.test("lines the server no longer keeps go, for a line saying so", async () => {
        await c.run("seq 1000");
        const cell = c.last.locator(".cell.stdout");
        // As the server would tell it, to keep its memory in bounds.
        await c.eval((el) => {
            const command = el.session.commands.at(-1);
            command.output.apply({type: "dropped", id: command.id, cell: 0, from: 450});
        });
        assert.equal(await cell.locator(".line.gone").innerText(), "450 lines are no longer kept.");
        assert.equal(await cell.locator(".block").count(), 3); // of 200: 400-599 on
        // Not loaded, the first is as tall as its lines kept.
        const first = await cell.locator(".block").first().evaluate((el) => [el.childElementCount, el.getBoundingClientRect().height, el.nextElementSibling.getBoundingClientRect().height]);
        assert.ok(!first[0] && Math.abs(first[1] / first[2] - 150 / 200) < 0.02, `${first}`);
        // The block partly gone loads from the first kept.
        await cell.locator(".line.gone").scrollIntoViewIfNeeded();
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block")?.childElementCount);
        assert.equal(await cell.locator(".block .line").first().innerText(), "451");
        // All of a short one gone, there's nothing to load: it says only that.
        await c.run("seq 6");
        const short = c.last.locator(".cell.stdout");
        await c.eval((el) => {
            const command = el.session.commands.at(-1);
            command.output.range = async () => "These lines are no longer kept.";
            command.output.apply({type: "dropped", id: command.id, cell: 0, from: 6});
        });
        await c.page.waitForTimeout(100);
        assert.equal(await short.locator(".line.gone").innerText(), "6 lines are no longer kept.");

        // Those it can't load go too, for the line, which says why.
        await c.run("seq 1000");
        const next = c.last.locator(".cell.stdout");
        await c.eval((el) => (el.session.commands.at(-1).output.range = async () => "The connection was lost."));
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .block:last-child .line:last-child")?.textContent === "1000");
        await c.page.waitForTimeout(50); // till it's followed to there
        await next.evaluate((el) => el.scrollIntoView());
        await c.page.waitForFunction(() => document.querySelector(".command:last-child .line.gone:not([hidden])"));
        assert.equal(await next.locator(".line.gone").innerText(), "The connection was lost.");
        const missing = await next.locator(".block:not(:has(.line))").evaluateAll((els) => els.map((e) => e.offsetHeight));
        assert.ok(missing.length && missing.every((h) => h === 0), `${missing}`);
    });

    await t.test("a line too long to be one looks and copies as one", async () => {
        await c.run("printf 'ab%.0s' {1..5000}; echo; echo next");
        const got = await c.eval(async (el) => {
            const {output} = el.session.commands.at(-1);
            const [a, b] = output.el.querySelectorAll(".block .line");
            const end = document.createRange(), start = document.createRange();
            end.selectNodeContents(a); start.selectNodeContents(b);
            const last = [...end.getClientRects()].at(-1), first = start.getClientRects()[0];
            getSelection().selectAllChildren(output.el);
            const selected = getSelection().toString();
            getSelection().removeAllRanges();
            return {lines: output.el.querySelectorAll(".block .line").length, all: (await output.allText()).text, selected, seam: [first.left - last.right, first.top - last.top]};
        });
        const want = `${"ab".repeat(5000)}\nnext\n`;
        assert.ok(got.lines > 2, `${got.lines} lines`);
        assert.ok(got.all === want, "copied whole");
        assert.ok(got.selected.trimEnd() === want.trimEnd(), "copied, selected");
        assert.ok(got.seam.every((d) => Math.abs(d) < 1), `apart by ${got.seam}`);
    });

    await t.test("a command's text is highlighted as it was typed, its lines too", async () => {
        await c.eval((el) => el.submit("echo 'two\nlines' # <b>"));
        await c.idle();
        const input = c.last.locator(".input-text");
        assert.equal(await input.textContent(), "echo 'two\nlines' # <b>");
        assert.equal(await input.locator(".tok-string").first().textContent(), "'two");
        assert.equal(await input.locator(".tok-comment").textContent(), "# <b>");
    });

    await t.test("a form feed starts a new page of output", async () => {
        await c.run(String.raw`printf 'one\ntwo\n\fthree\n\f\ffour\n'`);
        const cells = c.last.locator(".cell.stdout");
        assert.deepEqual(await cells.locator(".body").allInnerTexts(), ["one\ntwo", "three", "four"]);
        assert.deepEqual(await cells.evaluateAll((els) => els.map((el) => el.classList.contains("page"))), [false, true, true]);
        await c.run("seq 30 | pr -l 15 -h numbers");
        await c.shot("pages");
    });

    await t.test("Up recalls history, starting with what's typed", async () => {
        await c.run("echo first");
        await c.run("printf second");
        await c.prompt.click();
        await c.press("ArrowUp");
        assert.equal(await c.doc(), "printf second");
        await c.press("Control+a");
        await c.type("echo f");
        await c.press("ArrowUp");
        assert.equal(await c.doc(), "echo first");
        await c.press("Escape");
        await c.clear();
    });

    await t.test("Tab completes directories with a slash", async () => {
        await c.run("mkdir -p 'some dir' && touch afile");
        await c.prompt.click();
        await c.type("cd so");
        await c.press("Tab");
        await c.when((el) => el.prompt.state.doc.toString() !== "cd so");
        assert.equal(await c.doc(), "cd some\\ dir/");
        await c.clear();
    });

    await t.test("Ctrl-C interrupts", async () => {
        await c.start("sleep 30");
        await c.page.waitForTimeout(300);
        await c.press("Control+c");
        await c.idle();
        assert.equal(await c.last.locator(".cell.info").innerText(), "interrupted");
        // Not a failure: no red icon.
        assert.match(await c.last.getAttribute("class"), /\binterrupted\b/);
    });

    await t.test("a quick command never shows as running", async () => {
        await c.eval((el) => {
            window.flashed = false;
            new MutationObserver(() => {
                if (el.querySelector(".command.running, .cell.current.prompting")) window.flashed = true;
            }).observe(el, {subtree: true, attributes: true, childList: true});
        });
        await c.run("true");
        assert.equal(await c.page.evaluate(() => window.flashed), false);
    });

    await t.test("shows lines that come after their cell was drawn with nothing in it", async () => {
        await c.run("echo first");
        const shown = await c.eval(async (el) => {
            const frame = () => new Promise(requestAnimationFrame);
            const {output} = el.session.commandList.at(-1);
            output.apply({type: "cell", cell: 99, stream: "stdout"});
            output.flush(); // drawn while it's empty, it's hidden
            output.apply({type: "lines", cell: 99, from: 0, content: [[{text: "late"}]]});
            await frame();
            await frame();
            return output.el.lastElementChild.querySelector(".body").textContent;
        });
        assert.equal(shown, "late");
    });
});

test("a command still running, attached to again", {skip}, async (t) => {
    const {url} = await startServer();
    const c = await open(url);
    const {page} = c;
    const fromEnd = () => page.locator(".cells").evaluate((e) => Math.round(e.scrollHeight - e.scrollTop - e.clientHeight));
    await c.prompt.click();
    // A line that keeps changing.
    await page.keyboard.insertText("seq 500; while :; do printf '\\r%s' $RANDOM; sleep 0.005; done");
    await page.keyboard.press("Enter");
    await page.waitForSelector(".command.running");
    await page.reload();

    await t.test("shows as running, with its input, not the shell's prompt, below", async () => {
        await page.waitForSelector(".command.running .markers");
        assert.equal(await page.locator(".command.running .markers").evaluate((e) => getComputedStyle(e).visibility), "visible");
        const prompts = await page.evaluate(async () => {
            let n = 0;
            for (let i = 0; i < 40; i++) {
                n += document.querySelectorAll(".cell.current.idle").length;
                await new Promise((r) => setTimeout(r, 25));
            }
            return n;
        });
        assert.equal(prompts, 0);
    });

    await t.test("scrolls up by small steps, as a touchpad does, and back to the end", async () => {
        const atEnd = () => page.waitForFunction(() => {
            const e = document.querySelector(".cells");
            return e.scrollTop > 0 && e.scrollHeight - e.scrollTop - e.clientHeight < 4;
        }, null, {timeout: 5000});
        await atEnd();
        await page.mouse.move(300, 200);
        for (let i = 0; i < 70; i++) {
            await page.mouse.wheel(0, -1);
            await page.waitForTimeout(12);
        }
        assert.ok(await fromEnd() > 60, `${await fromEnd()} px from the end`);
        await page.mouse.wheel(0, 1000);
        await atEnd();
    });
});
