// What the app's own windows do that a browser's don't.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startApp, openWindow, skip} from "./harness.js";

test("a window of the app's own", {skip}, async (t) => {
    const {url} = await startApp();

    await t.test("the zoom keys size the text, which the app keeps", async () => {
        const w = await openWindow(url);
        await w.prompt.click();
        for (const k of ["Control+Equal", "Control+Shift+Equal", "Control+NumpadAdd", "Control+Minus", "Control+NumpadSubtract", "Control+0"]) await w.press(k);
        const sized = ["text:14", "text:15", "text:16", "text:15", "text:14", "text:0"];
        assert.deepEqual(await w.asked("text:"), sized);
        // A program that reads keys doesn't get them, as in a terminal's window.
        await w.start("bash -c 'read -rsn1 k; echo got $k'");
        await w.when((el) => el.session.raw);
        for (const k of ["Control+Equal", "Control+Minus"]) await w.press(k);
        assert.deepEqual(await w.asked("text:"), [...sized, "text:14", "text:0"]);
        await w.press("x");
        await w.page.getByText("got x").waitFor();
    });

    await t.test("the accent color changes as the user's does", async () => {
        const w = await openWindow(url);
        assert.equal((await w.asked("wails:runtime:ready")).length, 1, "Wails may run scripts");
        const color = () => w.page.locator(".cell.current.idle > .gutter").evaluate((el) => getComputedStyle(el).color);
        const ours = await color();
        // As native_windows.go does.
        await w.tell("accent", "rgb(3,131,135)");
        const teal = await color();
        assert.notEqual(teal, ours);
        await w.tell("accent", "rgb(227,0,140)");
        const pink = await color();
        assert.notEqual(pink, teal);
        await w.page.reload();
        await w.page.waitForSelector(".cell.current.idle");
        assert.equal(await color(), pink, "kept");
    });
});
