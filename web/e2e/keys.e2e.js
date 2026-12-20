// The keymap: moving between commands, selection mode, find, copy.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

for (const mac of [false, true]) {
    test(`keys${mac ? " on a Mac" : ""}`, {skip}, async (t) => {
        const {url} = await startServer();
        const c = await open(url, {mac});
        const Mod = mac ? "Meta" : "Control";
        for (const cmd of ["echo one", "seq 60", "echo three"]) await c.run(cmd);
        await c.eval(() => {
            window.leaked = [];
            window.addEventListener("keydown", (e) => {
                if (e.ctrlKey && !e.defaultPrevented && !["Control", "Shift", "Alt", "Meta"].includes(e.key)) window.leaked.push(e.key);
            });
        });

        await t.test("Ctrl-K and Ctrl-J move between commands, from anywhere", async () => {
            await c.prompt.click();
            const seen = [];
            for (const k of ["k", "k", "k", "j", "j", "j"]) {
                await c.press(`Control+${k}`);
                seen.push(await c.selected());
            }
            assert.deepEqual(seen, ["echo three", "seq 60", "echo one", "seq 60", "echo three", null]);
            await c.page.evaluate(() => document.activeElement.blur());
            await c.press("Control+k");
            assert.equal(await c.selected(), "echo three");
            await c.press("Escape");
        });

        await t.test(`${mac ? "Cmd" : "Ctrl"}-Up selects the previous command`, async () => {
            await c.prompt.click();
            await c.press(`${Mod}+ArrowUp`);
            assert.equal(await c.selected(), "echo three");
            await c.press("Escape");
            assert.equal(await c.selected(), null);
        });

        await t.test("selection mode reads with j and k, and folds with h and l", async () => {
            await c.prompt.click();
            await c.press("Control+k");
            await c.press("Control+k");
            assert.equal(await c.selected(), "seq 60");
            const top = () => c.page.evaluate(() => document.querySelector(".cells").scrollTop);
            // Scrolled smoothly: done once it's where it was going.
            const settled = () => c.page.waitForFunction(() => document.querySelector("rag-console").scroller.goal === null);
            const t0 = await top();
            await c.press("j");
            await settled();
            const t1 = await top();
            await c.press("k");
            await settled();
            assert.ok(t1 > t0, `j scrolls down: ${t0} → ${t1}`);
            assert.equal(await top(), t0);
            // Pressed in a row, they add up, while it's still scrolling.
            await c.press("j");
            await c.press("j");
            await settled();
            assert.equal(await top(), t0 + 2 * (t1 - t0));
            await c.press("k");
            await c.press("k");
            await settled();
            // h and l fold and unfold, as Left and Right do.
            const expanded = () => c.page.locator(".command.selected").getAttribute("aria-expanded");
            await c.press("h");
            assert.equal(await expanded(), "false");
            await c.press("l");
            assert.equal(await expanded(), "true");
            assert.equal(await c.selected(), "seq 60");
        });

        await t.test(`${mac ? "Cmd" : "Ctrl-Shift"}-C copies the selected command`, async () => {
            await c.press(mac ? "Meta+c" : "Control+Shift+C");
            await c.page.waitForSelector("rag-status .notice");
            const text = await c.page.evaluate(() => navigator.clipboard.readText());
            assert.ok(text.startsWith("$ seq 60\n1\n2\n"), text.slice(0, 20));
            await c.press("Escape");
        });

        await t.test("find steps through matches", async () => {
            await c.prompt.click();
            await c.press(`${Mod}+f`);
            await c.page.keyboard.type("5");
            await c.page.waitForFunction(() => document.querySelector("rag-console").finder.matches.length > 0);
            const cur = () => c.eval((el) => el.finder.current);
            const first = await cur();
            await c.press("F3");
            assert.equal(await cur(), first + 1);
            await c.press("Shift+Enter");
            assert.equal(await cur(), first);
            await c.press(`${Mod}+g`);
            assert.equal(await cur(), first + 1);
            await c.press(`${Mod}+Shift+G`);
            assert.equal(await cur(), first);
            await c.press("Escape");
            assert.equal(await c.eval((el) => el.finder.open), false);
        });

        await t.test("find in a command, closed, leaves the command selected", async () => {
            await c.prompt.click();
            await c.press(`${Mod}+ArrowUp`);
            const selected = await c.selected();
            assert.notEqual(selected, null);
            await c.press(`${Mod}+f`);
            await c.page.keyboard.type("5");
            await c.press("Escape");
            assert.equal(await c.selected(), selected);
            assert.ok(await c.page.evaluate(() => document.activeElement?.classList.contains("command")), "the command has the keyboard");
            await c.press("Escape");
            assert.equal(await c.selected(), null);
        });

        await t.test("find keeps up with output that arrives after typing", async () => {
            await c.run("sleep 0.5; echo needle-$((40+2))", {wait: false});
            await c.press(`${Mod}+f`);
            await c.page.keyboard.type("needle-42");
            await c.page.waitForFunction(() => document.querySelector(".find-status").textContent === "No matches");
            await c.idle();
            await c.page.waitForFunction(() => document.querySelector("rag-console").finder.matches.length === 1);
            await c.press("Escape");
        });

        await t.test("find finds in lines not loaded, and goes to them", async () => {
            // (Its input has no "haystack": ha""ystack.)
            await c.run(`seq 30000 | sed "s/^12345$/ha""ystack 12345 ha""ystack/"`);
            await c.press(`${Mod}+f`);
            await c.page.keyboard.type("haystack");
            await c.page.waitForFunction(() => /^[12] of 2/.test(document.querySelector(".find-status").textContent));
            const at = () => c.page.locator(".find-status").innerText().then((t) => t.slice(0, 1));
            const first = await at();
            // Gone to, its line is loaded, highlighted, and in view.
            const shown = () => c.page.evaluate(() => {
                const r = CSS.highlights.get("find-current")?.values().next().value;
                if (!r) return null;
                const range = document.createRange();
                range.setStart(r.startContainer, r.startOffset);
                range.setEnd(r.endContainer, r.endOffset);
                const box = range.getBoundingClientRect();
                return {text: range.toString(), line: r.startContainer.parentElement.closest(".line").textContent, inView: box.top > 0 && box.bottom < innerHeight};
            });
            const inView = async () => {
                for (let i = 0; i < 50 && !(await shown())?.inView; i++) await c.page.waitForTimeout(20);
                return shown();
            };
            assert.deepEqual(await inView(), {text: "haystack", line: "haystack 12345 haystack", inView: true});
            await c.press("Enter");
            assert.equal(await at(), first === "1" ? "2" : "1");
            assert.equal((await inView())?.inView, true);
            await c.press("Escape");
        });

        await t.test("prompt editing: Alt-Backspace, and the platform's keys", async () => {
            await c.prompt.click();
            await c.page.keyboard.type("echo hello world");
            await c.press("Alt+Backspace");
            assert.equal(await c.doc(), "echo hello ");
            await c.press("Control+a");
            await c.page.keyboard.type("X");
            assert.equal(await c.doc(), mac ? "Xecho hello " : "X"); // line start; select all
            await c.press(`${Mod}+a`);
            await c.press("Backspace");
        });

        await t.test(`${Mod === "Meta" ? "Cmd" : "Ctrl"}-D adds a cursor at the next match`, async () => {
            await c.prompt.click();
            await c.page.keyboard.type("mv foo foo.bak");
            await c.press("Home");
            for (let i = 0; i < 4; i++) await c.press("ArrowRight"); // in the first foo
            await c.press(`${Mod}+d`); // the word
            await c.press(`${Mod}+d`); // and the next foo
            await c.page.keyboard.type("bar");
            assert.equal(await c.doc(), "mv bar bar.bak");
            // Drawn, on the next frame: the browser shows only one.
            await c.page.locator(".current .cm-cursor").nth(1).waitFor();
            assert.equal(await c.page.locator(".current .cm-cursor").count(), 2);
            await c.press("Escape");
            await c.page.keyboard.type("!");
            assert.equal(await c.doc(), "mv bar! bar.bak"); // back to the main cursor
            assert.equal(await c.page.locator(".current .cm-cursorLayer").count(), 0);
            if (mac) {
                await c.press("Control+d"); // the Mac's delete forward, as anywhere
                assert.equal(await c.doc(), "mv bar!bar.bak");
            }
            await c.press("Control+c");
        });

        await t.test("Ctrl-C clears the prompt, which Ctrl-Z brings back", async () => {
            await c.prompt.click();
            await c.page.keyboard.type("echo half typed");
            await c.press("Control+c");
            assert.equal(await c.doc(), "");
            await c.press(`${Mod}+z`);
            assert.equal(await c.doc(), "echo half typed");
            await c.press("Control+c");
            await c.press("Control+c"); // on an empty line, too
            assert.equal(await c.doc(), "");
            // History starts again from the newest.
            await c.press("ArrowUp");
            const newest = await c.doc();
            await c.press("ArrowUp");
            await c.press("Control+c");
            await c.press("ArrowUp");
            assert.equal(await c.doc(), newest);
            await c.press("Control+c");
        });

        await t.test("Alt-Left and Alt-Right go back and forth through directories", async () => {
            await c.prompt.click();
            const dir = () => c.page.evaluate(() => document.querySelector("rag-console").session.dir);
            const start = await dir();
            await c.run("cd /");
            await c.prompt.click();
            await c.press("Alt+ArrowLeft");
            await c.page.waitForFunction((d) => document.querySelector("rag-console").session.dir === d, start);
            await c.press("Alt+ArrowRight");
            await c.page.waitForFunction(() => document.querySelector("rag-console").session.dir === "/");
            // Each command's markers name the directory it ran in.
            await c.run("true");
            assert.deepEqual(await c.page.evaluate(() => {
                const dir = [...document.querySelectorAll(".command .markers .dir")].at(-1);
                return [dir?.textContent, dir?.getAttribute("title")];
            }), ["/", "/"]);
            // With text, they move by word, as in fish.
            await c.page.keyboard.type("echo one two");
            await c.press("Alt+ArrowLeft");
            await c.page.keyboard.type("X");
            assert.equal(await c.doc(), "echo one Xtwo");
            await c.press("Control+c");
            assert.equal(await dir(), "/");
            await c.run(`cd ${JSON.stringify(start)}`);
        });

        await t.test("the browser's shortcuts are off, but for a few", async () => {
            await c.eval(() => {
                window.reached = [];
                window.addEventListener("keydown", (e) => {
                    if (!["Control", "Shift", "Alt", "Meta"].includes(e.key)) setTimeout(() => e.defaultPrevented || window.reached.push(e.key));
                });
            });
            const C = mac ? "Meta" : "Control";
            const off = [`${C}+s`, `${C}+p`, `${C}+o`, `${C}+u`, `${C}+h`, `${C}+r`, "F5", "F6", "F7", "F1",
                ...(mac ? ["Meta+BracketLeft", "Meta+ArrowLeft"] : ["Alt+ArrowLeft", "Alt+ArrowRight", "Alt+d", "Alt+Home"])];
            const contexts = {
                prompt: () => c.prompt.click(),
                selection: async () => { await c.prompt.click(); await c.press("Control+k"); },
                nowhere: async () => { await c.prompt.click(); await c.page.evaluate(() => document.activeElement.blur()); },
            };
            for (const [name, setup] of Object.entries(contexts)) {
                for (const k of off) {
                    await setup();
                    await c.eval(() => { window.reached = []; });
                    await c.page.keyboard.press(k);
                    await c.page.waitForTimeout(10);
                    assert.deepEqual(await c.page.evaluate(() => window.reached), [], `${k} ${name}`);
                    await c.press("Escape");
                    await c.press("Control+c");
                }
            }
            // Zoom is the browser's still.
            await c.prompt.click();
            for (const k of [`${C}+Equal`, `${C}+Minus`, `${C}+0`]) {
                await c.eval(() => { window.reached = []; });
                await c.page.keyboard.press(k);
                await c.page.waitForFunction(() => window.reached.length > 0, null, {timeout: 2000}).catch(() => {});
                assert.equal((await c.page.evaluate(() => window.reached)).length, 1, k);
            }
            // Meant to reach the browser.
            await c.eval(() => { window.leaked = []; });
        });

        await t.test("no Ctrl key reached the browser", async () => {
            assert.deepEqual(await c.page.evaluate(() => window.leaked), []);
        });

        assert.deepEqual(c.errors, []);
    });
}
