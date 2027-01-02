import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync, readdirSync} from "node:fs";
import {posix} from "node:path";
import {VERSION, keeps, shellEnv} from "../server.js";

const read = (/** @type {string} */ path) => readFileSync(new URL(path, import.meta.url), "utf8");

test("speaks the server's version of the protocol", () => {
    assert.match(read("../../cmd/console/session/protocol/protocol.go"), new RegExp(`^const Version = ${VERSION}$`, "m"));
});

test("shells don't get VS Code's own environment", () => {
    assert.deepEqual(
        shellEnv({PATH: "/bin", ELECTRON_RUN_AS_NODE: "1", VSCODE_PID: "1", VSCODE_IPC_HOOK_CLI: "/s", EDITOR: "vi"}),
        {PATH: "/bin", VSCODE_IPC_HOOK_CLI: "/s", EDITOR: "vi"},
    );
});

test("keeps sessions where it's set to", () => {
    const where = [undefined, "wsl", "ssh-remote", "tunnel"];
    assert.deepEqual(where.map((w) => keeps("never", w)), [false, false, false, false]);
    assert.deepEqual(where.map((w) => keeps("remote", w)), [false, false, true, true]);
    assert.deepEqual(where.map((w) => keeps("always", w)), [true, true, true, true]);
});

test("the page uses the client, and none of its app", () => {
    // What each module imports, from the page's on.
    const seen = new Set();
    const visit = (/** @type {string} */ path) => {
        if (seen.has(path)) return;
        seen.add(path);
        for (const [, to] of read(path).matchAll(/^(?:import|export) [^;]*?from "([^"]+)";/gm)) {
            if (to.startsWith("@console/")) visit(`../../web/src/${to.slice(9)}`);
            else if (to.startsWith(".")) visit(posix.join(posix.dirname(path), to));
        }
    };
    visit("../webview/main.js");
    assert.ok(seen.has("../../web/src/console/session.js"));
    // Those that are packaged with it.
    const others = [...seen].filter((path) => !/^\.\.\/(webview|\.\.\/web\/src\/(console|ui))\//.test(path));
    assert.deepEqual(others, []);
});

test("the client knows nothing of VS Code", () => {
    for (const f of readdirSync(new URL("../../web/src/", import.meta.url), {recursive: true, encoding: "utf8"})) {
        if (!f.endsWith(".js")) continue;
        assert.doesNotMatch(read(`../../web/src/${f}`), /acquireVsCodeApi|--vscode-/, f);
    }
});
