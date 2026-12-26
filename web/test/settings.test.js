import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {SETTINGS, settingsOf} from "../src/settings.js";

test("settings are the file's, and as usual where it doesn't say, or can't be right", () => {
    assert.deepEqual(settingsOf({}), {settings: {font: "", fontSize: 13, prompt: []}, wrong: []});
    assert.deepEqual(settingsOf({font: "Hack", fontSize: "15", prompt: ["git"], later: 1}), {settings: {font: "Hack", fontSize: 13, prompt: ["git"]}, wrong: ["fontSize"]});
    assert.deepEqual(settingsOf({fontSize: 1000, prompt: ["gti"]}).wrong, ["fontSize", "prompt"]);
});

test("what the prompt may show is as in VS Code's setting", () => {
    const {properties} = JSON.parse(readFileSync(new URL("../../vscode/package.json", import.meta.url), "utf8")).contributes.configuration;
    const {items} = properties["raggedyConsole.prompt"];
    assert.ok(SETTINGS.prompt.valid(items.enum));
});
