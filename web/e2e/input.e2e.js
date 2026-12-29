// Input to running commands: prompts, passwords, paging.
import {test} from "node:test";
import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {startServer, open, skip} from "./harness.js";

test("input to running commands", {skip}, async (t) => {
    const {url} = await startServer();
    const c = await open(url);
    const current = () => c.page.locator(".cell.current").getAttribute("class");

    await t.test("a prompt is highlighted and goes before the input", async () => {
        await c.start('read -p "Your name: " name; echo "hi $name"');
        await c.page.waitForSelector(".cell.current.prompting");
        assert.equal(await c.page.locator(".cell.current .prompt-text").innerText(), "Your name: ");
        await c.type("Ada");
        await c.press("Enter");
        await c.idle();
        assert.match(await c.output(), /hi Ada/);
        // What was typed is a cell of its own, input, between the output,
        // after its prompt, as it was typed.
        assert.deepEqual(await c.cells(), [["stdin", "Your name: Ada"], ["stdout", "hi Ada"]]);
        assert.equal(await c.last.locator(".cell.stdin .lead.stderr").innerText(), "Your name: ");
    });

    await t.test("a password gets a hidden field", async () => {
        await c.start('read -s -p "Password: " pw; echo; echo "${#pw} chars"');
        await c.page.waitForSelector(".secret-input:focus");
        await c.type("hunter2");
        await c.press("Enter");
        await c.idle();
        assert.match(await c.output(), /7 chars/);
        assert.doesNotMatch(await c.output(), /hunter2/);
        assert.equal(await c.last.locator(".cell.stdin").count(), 0);
        assert.ok(await c.focused(), "focus is back at the prompt");
    });

    await t.test("Ctrl-Z on an empty line suspends, and fg goes on", async () => {
        await c.start("cat");
        await c.job("cat");
        await c.press("Control+z");
        await c.idle();
        assert.match(await c.last.innerText(), /suspended/);
        assert.doesNotMatch(await c.last.getAttribute("class"), /failed/);
        await c.start("fg");
        await c.job("cat");
        await c.type("hello");
        await c.press("Control+z"); // with text, undo
        assert.equal(await c.doc(), "");
        await c.press("Control+d");
        await c.idle();
    });

    await t.test("what's typed ahead goes to the prompt, not the next command", async () => {
        await c.start("sleep 1");
        await c.job("sleep");
        await c.type("echo ahead");
        await c.press("Enter");
        await c.idle();
        assert.equal(await c.doc(), "echo ahead");
        await c.press("Enter");
        await c.idle();
        assert.equal(await c.output(), "ahead");
    });

    await t.test("a busy command isn't prompting", async () => {
        await c.start("for i in $(seq 10); do echo $i; sleep 0.05; done");
        await c.page.waitForTimeout(300);
        assert.doesNotMatch(await current(), /prompting/);
        await c.idle();
    });

    await t.test("paged output reads on, says it's paused, and Ctrl-C ends it", async () => {
        await c.start("seq 300000 | $PAGER");
        await c.page.waitForSelector(".cell.current.paused");
        assert.equal(await c.page.locator(".paused-note").innerText(), "Paused · more output loads as you read");
        const lines = () => c.eval((el) => el.session.commands.at(-1).pager?.lines ?? 0);
        const before = await lines();
        for (let i = 0; i < 10; i++) await c.press("Space");
        await c.when((el, n) => el.session.commands.at(-1).pager.lines > n, before);
        await c.press("Control+c");
        await c.idle();
        assert.doesNotMatch(await current(), /paused/);
    });

    await t.test("paged output is all there once its program has ended, so the prompt is where it's gone to", async () => {
        await c.start("seq 20000 | $PAGER");
        await c.when((el) => el.session.commands.at(-1).pager?.state === "end");
        assert.ok(!await c.focused(), "it's to be read, from its top");
        assert.equal(await c.eval((el) => el.querySelector(".command:last-child").getBoundingClientRect().top >= el.querySelector(".cells").getBoundingClientRect().top - 1), true);
        const atEnd = () => c.eval((el) => {
            const cells = el.querySelector(".cells");
            return cells.scrollHeight - cells.scrollTop - cells.clientHeight < 1 && cells.scrollHeight > 100000;
        });
        await c.press("Control+j");
        await c.page.waitForTimeout(300);
        assert.ok(await c.focused());
        assert.ok(await atEnd());
        await c.last.getByText("20000", {exact: true}).first().waitFor();
        // And what's between is fetched as it's come to.
        await c.eval((el) => (el.querySelector(".cells").scrollTop /= 2));
        await c.page.waitForFunction(() => {
            const box = document.querySelector(".cells").getBoundingClientRect();
            return /^\d{4,5}$/m.test(document.elementFromPoint(box.left + 60, box.top + 100)?.textContent ?? "");
        });
        // Ctrl-L goes there too.
        await c.press("Control+l");
        await c.press("Control+l");
        await c.page.waitForTimeout(300);
        assert.ok(await atEnd());
        await c.clear();
    });

    await t.test("a program reading keys gets each as typed, and shows its cursor", async () => {
        // One key, no Enter: shown after its prompt, as typed.
        await c.start('read -n1 -p "Continue? [y/n] " k; echo; echo "got $k"');
        await c.raw();
        assert.equal(await c.page.locator(".cell.current.raw").evaluate((el) => el.getBoundingClientRect().height), 0, "no input row");
        await c.type("y");
        await c.idle();
        assert.match(await c.output(), /got y/);
        assert.equal(await c.last.locator(".cell.stdin > .body").innerText(), "Continue? [y/n] y");

        // A menu: arrows move it, Enter picks; its cursor is in its output.
        await c.start(String.raw`printf '%s\n' 'i=0; while :; do printf "\r> %d " $i; IFS= read -rsn1 k; case $k in $'"'"'\e'"'"') read -rsn2 k; [ "$k" = "[B" ] && i=$((i+1));; "") break;; esac; done; echo; echo "picked $i"' > menu.sh && bash menu.sh`);
        await c.raw();
        await c.last.locator(".caret").waitFor();
        await c.press("ArrowDown");
        await c.press("ArrowDown");
        await c.press("Enter");
        await c.idle();
        assert.match(await c.output(), /picked 2/);
        assert.equal(await c.page.locator(".caret").count(), 0, "no cursor once it's done");
        assert.ok(await c.focused(), "focus is back at the prompt");

        // Only what it wrote while it read keys is a terminal's: from its
        // prompt's line on, not the output before or after.
        await c.start(`echo one; echo two; printf "Continue? [Y/n] "; read -rsn1 k; echo "$k"; sleep 0.5; echo after`);
        await c.raw();
        await c.type("y");
        await c.idle();
        const cells = await c.last.locator(".cell.stdout:not([hidden])").evaluateAll((els) =>
            els.map((el) => [el.classList.contains("interactive"), el.querySelector(".body").innerText.trim()]));
        assert.deepEqual(cells, [[false, "one\ntwo"], [true, "Continue? [Y/n] y"], [false, "after"]]);

        // Windows' window keys are left to it, at the prompt and to a
        // program reading keys: WebView2 would let the page keep them.
        const leftAlone = (key) => c.page.evaluate(async (key) => {
            let prevented = null;
            const see = (e) => (prevented = e.defaultPrevented);
            addEventListener("keydown", see);
            const [mods, k] = [key.split("+").slice(0, -1), key.split("+").at(-1)];
            const ev = new KeyboardEvent("keydown", {key: k, altKey: mods.includes("Alt"), bubbles: true, cancelable: true});
            document.activeElement?.dispatchEvent(ev);
            removeEventListener("keydown", see);
            return prevented === false;
        }, key);
        assert.ok(await leftAlone("Alt+F4"), "Alt-F4 at the prompt");
        await c.start("IFS= read -rsn1 k");
        await c.raw();
        assert.ok(await leftAlone("Alt+F4"), "Alt-F4 in a program reading keys");
        assert.ok(await leftAlone("Alt+ "), "Alt-Space in a program reading keys");
        await c.type("x");
        await c.idle();

        // Ctrl keys are the program's, as a terminal sends them; Ctrl-Shift
        // ones the app's.
        await c.start(String.raw`IFS= read -rsn1 a; IFS= read -rsn6 b; IFS= read -rsn1 d; printf '%q %q %q\n' "$a" "$b" "$d"`);
        await c.raw();
        await c.press("Control+v");
        await c.press("Control+ArrowUp");
        await c.press("Control+Shift+ArrowUp");
        assert.notEqual(await c.selected(), null, "Ctrl-Shift-Up selected a command");
        await c.page.locator(".raw-input").focus();
        await c.press("Control+l");
        await c.idle();
        assert.equal((await c.output()).trim(), String.raw`$'\026' $'\E[1;5A' $'\f'`);
    });

    await t.test("keys and pastes are sent as the program asks", async () => {
        await c.start(String.raw`printf '\e[?2004h\e[?1h'; IFS= read -rsN18 a; printf '\e[?2004l\e[?1l%q\n' "$a"`);
        await c.raw();
        await c.when((el) => el.session.running?.keys.bracketedPaste);
        await c.page.locator(".raw-input").evaluate((el) => {
            el.value = "a\nb";
            el.dispatchEvent(new InputEvent("input", {inputType: "insertFromPaste", bubbles: true}));
        });
        await c.press("ArrowUp");
        await c.idle();
        assert.equal((await c.output()).trim(), String.raw`$'\E[200~a\nb\E[201~\EOA'`);
    });

    // bc reads lines with GNU readline where it's linked with it (Debian, Ubuntu).
    const bc = spawnSync("sh", ["-c", "ldd \"$(command -v bc)\" | grep -q libreadline"]).status === 0;
    await t.test("a program reading lines in readline gets them as input", {skip: !bc && "no bc with readline"}, async () => {
        await c.start("bc -q");
        await c.page.waitForFunction(() => document.querySelector(".cell.current")?.classList.contains("stdin"));
        assert.ok(await c.focused(), "our editor, not raw keys");
        await c.type("6*7");
        await c.press("Enter");
        for (let i = 0; i < 50 && !(await c.output()).includes("42"); i++) await c.page.waitForTimeout(50);
        // Up is bc's history, not the shell's.
        await c.press("ArrowUp");
        assert.equal(await c.doc(), "6*7");
        await c.press("ArrowDown");
        assert.equal(await c.doc(), "");
        await c.type("quit");
        await c.press("Enter");
        await c.idle();
        assert.deepEqual(await c.cells(), [["stdin", "6*7"], ["stdout", "42"], ["stdin", "quit"]]);
    });
});
