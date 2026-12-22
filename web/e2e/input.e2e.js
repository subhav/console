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
        await c.run('read -p "Your name: " name; echo "hi $name"', {wait: false});
        await c.page.waitForSelector(".cell.current.prompting");
        assert.equal(await c.page.locator(".cell.current .prompt-text").innerText(), "Your name: ");
        await c.page.keyboard.type("Ada");
        await c.press("Enter");
        await c.idle();
        assert.match(await c.lastOutput(), /hi Ada/);
        // What was typed is a cell of its own, input, between the output,
        // after its prompt, as it was typed.
        const cells = await c.page.locator(".command").last().locator(".cell:not(.input):not([hidden])").evaluateAll((els) =>
            els.map((el) => [el.classList[1], el.querySelector(".body").textContent.trim()]));
        assert.deepEqual(cells, [["stdin", "Your name: Ada"], ["stdout", "hi Ada"]]);
        assert.equal(await c.page.locator(".command").last().locator(".cell.stdin .lead.stderr").innerText(), "Your name: ");
    });

    await t.test("a password gets a hidden field", async () => {
        await c.run('read -s -p "Password: " pw; echo; echo "${#pw} chars"', {wait: false});
        await c.page.waitForSelector(".secret-input:focus");
        await c.page.keyboard.type("hunter2");
        await c.press("Enter");
        await c.idle();
        assert.match(await c.lastOutput(), /7 chars/);
        assert.doesNotMatch(await c.lastOutput(), /hunter2/);
        assert.equal(await c.page.locator(".command").last().locator(".cell.stdin").count(), 0);
        assert.ok(await c.page.evaluate(() => document.activeElement?.classList.contains("cm-content")), "focus is back at the prompt");
    });

    await t.test("Ctrl-Z on an empty line suspends, and fg goes on", async () => {
        const last = c.page.locator(".command").last();
        await c.run("cat", {wait: false});
        await c.page.waitForFunction(() => document.querySelector("rag-console").session.running?.job?.name === "cat");
        await c.press("Control+z");
        await c.idle();
        assert.match(await last.innerText(), /suspended/);
        assert.doesNotMatch(await last.getAttribute("class") ?? "", /failed/);
        await c.run("fg", {wait: false});
        await c.page.waitForFunction(() => document.querySelector("rag-console").session.running?.job?.name === "cat");
        await c.page.keyboard.type("hello");
        await c.press("Control+z"); // with text, undo
        assert.equal(await c.eval((el) => el.prompt.state.doc.toString()), "");
        await c.press("Control+d");
        await c.idle();
    });

    await t.test("what's typed ahead goes to the prompt, not the next command", async () => {
        await c.run("sleep 1", {wait: false});
        await c.page.waitForFunction(() => document.querySelector("rag-console").session.running?.job?.name === "sleep");
        await c.page.keyboard.type("echo ahead");
        await c.press("Enter");
        await c.idle();
        assert.equal(await c.eval((el) => el.prompt.state.doc.toString()), "echo ahead");
        await c.press("Enter");
        await c.idle();
        assert.equal(await c.lastOutput(), "ahead");
    });

    await t.test("a busy command isn't prompting", async () => {
        await c.run("for i in $(seq 10); do echo $i; sleep 0.05; done", {wait: false});
        await c.page.waitForTimeout(300);
        assert.doesNotMatch(await current(), /prompting/);
        await c.idle();
    });

    await t.test("paged output reads on, says it's paused, and Ctrl-C ends it", async () => {
        await c.run("seq 300000 | $PAGER", {wait: false});
        await c.page.waitForSelector(".cell.current.paused");
        assert.equal(await c.page.locator(".paused-note").innerText(), "Paused · more output loads as you read");
        const lines = () => c.eval((el) => el.session.commands.at(-1).pager?.lines ?? 0);
        const before = await lines();
        for (let i = 0; i < 10; i++) await c.press("Space");
        await c.page.waitForFunction((n) => document.querySelector("rag-console").session.commands.at(-1).pager.lines > n, before);
        await c.press("Control+c");
        await c.idle();
        assert.doesNotMatch(await current(), /paused/);
    });

    assert.deepEqual(c.errors, []);

    await t.test("a program reading keys gets each as typed, and shows its cursor", async () => {
        const rawFocused = () => c.page.waitForFunction(() => document.activeElement?.classList.contains("raw-input"));
        // One key, no Enter: shown after its prompt, as typed.
        await c.run('read -n1 -p "Continue? [y/n] " k; echo; echo "got $k"', {wait: false});
        await rawFocused();
        assert.equal(await c.page.locator(".cell.current.raw").evaluate((el) => el.getBoundingClientRect().height), 0, "no input row");
        await c.page.keyboard.type("y");
        await c.idle();
        assert.match(await c.lastOutput(), /got y/);
        assert.equal(await c.page.locator(".command").last().locator(".cell.stdin > .body").innerText(), "Continue? [y/n] y");

        // A menu: arrows move it, Enter picks; its cursor is in its output.
        await c.run(String.raw`printf '%s\n' 'i=0; while :; do printf "\r> %d " $i; IFS= read -rsn1 k; case $k in $'"'"'\e'"'"') read -rsn2 k; [ "$k" = "[B" ] && i=$((i+1));; "") break;; esac; done; echo; echo "picked $i"' > menu.sh && bash menu.sh`, {wait: false});
        await rawFocused();
        await c.page.locator(".command").last().locator(".caret").waitFor();
        await c.page.keyboard.press("ArrowDown");
        await c.page.keyboard.press("ArrowDown");
        await c.page.keyboard.press("Enter");
        await c.idle();
        assert.match(await c.lastOutput(), /picked 2/);
        assert.equal(await c.page.locator(".caret").count(), 0, "no cursor once it's done");
        assert.ok(await c.page.evaluate(() => document.activeElement?.classList.contains("cm-content")), "focus is back at the prompt");

        // Only what it wrote while it read keys is a terminal's: from its
        // prompt's line on, not the output before or after.
        await c.run(`echo one; echo two; printf "Continue? [Y/n] "; read -rsn1 k; echo "$k"; sleep 0.5; echo after`, {wait: false});
        await rawFocused();
        await c.page.keyboard.type("y");
        await c.idle();
        const cells = await c.page.locator(".command").last().locator(".cell.stdout:not([hidden])").evaluateAll((els) =>
            els.map((el) => [el.classList.contains("interactive"), /** @type {HTMLElement} */ (el.querySelector(".body")).innerText.trim()]));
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
        await c.run("IFS= read -rsn1 k", {wait: false});
        await rawFocused();
        assert.ok(await leftAlone("Alt+F4"), "Alt-F4 in a program reading keys");
        assert.ok(await leftAlone("Alt+ "), "Alt-Space in a program reading keys");
        await c.page.keyboard.type("x");
        await c.idle();

        // Ctrl keys are the program's, as a terminal sends them; Ctrl-Shift
        // ones the app's.
        await c.run(String.raw`IFS= read -rsn1 a; IFS= read -rsn6 b; IFS= read -rsn1 d; printf '%q %q %q\n' "$a" "$b" "$d"`, {wait: false});
        await rawFocused();
        await c.press("Control+v");
        await c.press("Control+ArrowUp");
        await c.press("Control+Shift+ArrowUp");
        assert.notEqual(await c.selected(), null, "Ctrl-Shift-Up selected a command");
        await c.page.locator(".raw-input").focus();
        await c.press("Control+l");
        await c.idle();
        assert.equal((await c.lastOutput()).trim(), String.raw`$'\026' $'\E[1;5A' $'\f'`);
    });

    await t.test("keys and pastes are sent as the program asks", async () => {
        await c.run(String.raw`printf '\e[?2004h\e[?1h'; IFS= read -rsN18 a; printf '\e[?2004l\e[?1l%q\n' "$a"`, {wait: false});
        await c.page.waitForFunction(() => document.activeElement?.classList.contains("raw-input"));
        await c.page.waitForFunction(() => document.querySelector("rag-console").session.running?.keys.bracketedPaste);
        await c.page.locator(".raw-input").evaluate((el) => {
            el.value = "a\nb";
            el.dispatchEvent(new InputEvent("input", {inputType: "insertFromPaste", bubbles: true}));
        });
        await c.press("ArrowUp");
        await c.idle();
        assert.equal((await c.lastOutput()).trim(), String.raw`$'\E[200~a\nb\E[201~\EOA'`);
    });


    // bc reads lines with GNU readline where it's linked with it (Debian, Ubuntu).
    const bc = spawnSync("sh", ["-c", "ldd \"$(command -v bc)\" | grep -q libreadline"]).status === 0;
    await t.test("a program reading lines in readline gets them as input", {skip: !bc && "no bc with readline"}, async () => {
        await c.run("bc -q", {wait: false});
        await c.page.waitForFunction(() => document.querySelector(".cell.current")?.classList.contains("stdin"));
        assert.ok(await c.page.evaluate(() => document.activeElement?.classList.contains("cm-content")), "our editor, not raw keys");
        await c.page.keyboard.type("6*7");
        await c.press("Enter");
        for (let i = 0; i < 50 && !(await c.lastOutput()).includes("42"); i++) await c.page.waitForTimeout(50);
        // Up is bc's history, not the shell's.
        const editor = () => c.doc();
        await c.press("ArrowUp");
        assert.equal(await editor(), "6*7");
        await c.press("ArrowDown");
        assert.equal(await editor(), "");
        await c.page.keyboard.type("quit");
        await c.press("Enter");
        await c.idle();
        const cells = await c.page.locator(".command").last().locator(".cell:not(.input):not([hidden])").evaluateAll((els) =>
            els.map((el) => [el.classList[1], el.querySelector(".body").textContent.trim()]));
        assert.deepEqual(cells, [["stdin", "6*7"], ["stdout", "42"], ["stdin", "quit"]]);
    });

});
