// Programs that ask the terminal for its colors are told the window's,
// which change with the system's light or dark mode.
import {test} from "node:test";
import assert from "node:assert/strict";
import {startServer, open, skip} from "./harness.js";

const ask = `stty -icanon -echo; printf '\\e]11;?\\a' >/dev/tty; IFS= read -rs -d '\\' -t 2 a; stty sane; echo "\${a#*;}"`;

test("terminal queries", {skip}, async () => {
    const {url} = await startServer();
    const c = await open(url);
    await c.page.emulateMedia({colorScheme: "light"});
    await c.run(ask);
    assert.match(await c.lastOutput(), /^rgb:ffff\/ffff\/ffff/m);
    await c.page.emulateMedia({colorScheme: "dark"});
    await c.run(ask);
    assert.match(await c.lastOutput(), /^rgb:1e1e\/1e1e\/1e1e/m);
    assert.deepEqual(c.errors, []);
});
