import {test} from "node:test";
import assert from "node:assert/strict";
import {globSync, readFileSync} from "node:fs";

test("what's in ui/ is of no app in particular: it imports only its like, and libraries, types too", () => {
    const files = globSync("src/ui/*.js", {cwd: new URL("..", import.meta.url)});
    assert.ok(files.length > 10);
    for (const path of files) {
        const from = [...readFileSync(new URL(`../${path}`, import.meta.url), "utf8").matchAll(/(?:\bfrom|\bimport\(?) ?"(\.[^"]+)"/g)].map(([, name]) => name);
        assert.deepEqual(from.filter((name) => !/^\.\/[\w-]+\.js$/.test(name)), [], path);
    }
});
