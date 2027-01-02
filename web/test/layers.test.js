import {test} from "node:test";
import assert from "node:assert/strict";
import {globSync, readFileSync} from "node:fs";
import {posix} from "node:path";

/** What each folder of src/ may import from, types too: itself, and these. The app's may from any. */
const LAYERS = {
    ui: [], // it's of no app in particular
    console: ["ui"],
    agent: ["ui", "console"],
};
/** And what they're handed by the app, which they say the type of. */
const HANDED = ["src/app/connection.js", "src/app/panel.js"];

for (const [layer, below] of Object.entries(LAYERS)) {
    test(`what's in ${layer}/ imports only its like${below.map((b) => `, or ${b}/`).join("")}`, () => {
        const files = globSync(`src/${layer}/*.{js,ts}`, {cwd: new URL("..", import.meta.url)});
        assert.ok(files.length > 10);
        for (const path of files) {
            const from = [...readFileSync(new URL(`../${path}`, import.meta.url), "utf8").matchAll(/(?:\bfrom|\bimport\(?) ?"(\.[^"]+)"/g)]
                .map(([, name]) => posix.join("src", layer, name));
            assert.deepEqual(from.filter((to) => ![layer, ...below].includes(to.split("/")[1]) && !(layer === "agent" && HANDED.includes(to))), [], path);
        }
    });
}
