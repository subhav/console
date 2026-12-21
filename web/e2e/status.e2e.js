// The status bar and the title: where commands run, who has the terminal,
// the modes that change what keys do, and the shell's state.
import {test} from "node:test";
import assert from "node:assert/strict";
import {hostname} from "node:os";
import {startServer, open, skip} from "./harness.js";

test("status", {skip}, async (t) => {
    const {url} = await startServer({env: {SSH_CONNECTION: ""}});
    const c = await open(url);
    const bar = c.page.locator("rag-status");

    await t.test("the folder, home as ~; the shell; the title", async () => {
        assert.equal(await bar.locator("[role=status]").innerText(), "~/project");
        assert.equal(await bar.locator(".shell").innerText(), "bash");
        assert.equal(await c.page.title(), "project - bash - Console");
    });

    await t.test("the title says what's running", async () => {
        await c.prompt.fill("sleep 3");
        await c.page.keyboard.press("Enter");
        await c.page.waitForFunction(() => document.title === "project - sleep - Console");
        await c.page.keyboard.press("Control+c");
        await c.page.waitForFunction(() => document.title === "project - bash - Console");
    });

    await t.test("a selected command is a mode", async () => {
        await c.run("echo hi");
        await c.page.keyboard.press("Control+ArrowUp");
        await c.page.waitForFunction(() => document.querySelector("rag-status")?.textContent?.includes("Selection"));
        await c.page.keyboard.press("Escape");
        await c.page.waitForFunction(() => !document.querySelector("rag-status")?.textContent?.includes("Selection"));
    });

    await t.test("the shell's state: a venv a command activated, until it's gone", async () => {
        const right = bar.locator(":scope > :last-child");
        await c.run("export VIRTUAL_ENV=$PWD/app/.venv");
        await c.page.waitForFunction(() => document.querySelector("rag-status > :last-child")?.textContent === "app · bash");
        assert.equal(await right.locator("[title=venv]").innerText(), "app");
        await c.run("unset VIRTUAL_ENV");
        await c.page.waitForFunction(() => document.querySelector("rag-status > :last-child")?.textContent === "bash");
    });

    await t.test("in a repo: its branch, and the prompt's path from its folder", async () => {
        const prompt = c.page.locator(".cell.current .dir");
        await c.run("mkdir -p repo/.git repo/web/src && echo 'ref: refs/heads/main' > repo/.git/HEAD && cd repo/web/src");
        await c.page.waitForFunction(() => document.querySelector("rag-status > :last-child")?.textContent === "main · bash");
        assert.equal(await prompt.innerText(), "repo/web/src");
        if (process.env.SHOTS) await c.page.screenshot({path: `${process.env.SHOTS}/repo.png`});
        // A command that switches branches.
        await c.run("echo 'ref: refs/heads/fix' > ../../.git/HEAD");
        await c.page.waitForFunction(() => document.querySelector("rag-status > :last-child")?.textContent === "fix · bash");
        await c.run("cd ../../..");
        await c.page.waitForFunction(() => document.querySelector("rag-status > :last-child")?.textContent === "bash");
        assert.equal(await prompt.innerText(), "project");
    });

    await t.test("over ssh, the machine's name goes first", async () => {
        const {url} = await startServer({env: {SSH_CONNECTION: "10.0.0.1 50000 10.0.0.2 22"}});
        const remote = await open(url);
        const host = hostname().split(".")[0];
        assert.equal(await remote.page.locator("rag-status [role=status]").innerText(), "~/project");
        assert.equal(await remote.page.locator("rag-status button").innerText(), host);
        assert.equal(await remote.page.title(), `${host}:project - bash - Console`);
    });
});
