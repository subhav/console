import {test} from "node:test";
import assert from "node:assert/strict";
import {globSync, readFileSync} from "node:fs";

test("sheets name -webkit-user-select so, or WebKit doesn't know it", () => {
    const sheets = globSync("{static,src}/**/*.{css,js}", {cwd: new URL("..", import.meta.url)});
    assert.ok(sheets.length > 10);
    for (const path of sheets) assert.doesNotMatch(readFileSync(new URL(`../${path}`, import.meta.url), "utf8"), /[^-]user-select/, path);
});

test("no two animations have the same name, as the page has all the platforms' sheets, and the last would win", () => {
    const names = globSync("static/**/*.css", {cwd: new URL("..", import.meta.url)})
        .flatMap((path) => [...readFileSync(new URL(`../${path}`, import.meta.url), "utf8").matchAll(/@keyframes ([\w-]+)/g)].map(([, name]) => name));
    assert.ok(names.length > 10);
    assert.deepEqual(names.filter((name, i) => names.indexOf(name) !== i), []);
});
