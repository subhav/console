import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {SETTINGS, settingsOf} from "../src/settings.js";

const ALL = ["git", "jj", "venv", "conda", "nix", "container"];

test("settings are the file's, and as usual where it doesn't say, or can't be right", () => {
    assert.deepEqual(settingsOf({}), {settings: {font: "", fontSize: 13, lightTheme: "", darkTheme: "", colors: {}, status: ALL, statusIn: "bar"}, wrong: []});
    assert.deepEqual(settingsOf({font: "Hack", fontSize: "15", status: ["git"], later: 1}), {settings: {font: "Hack", fontSize: 13, lightTheme: "", darkTheme: "", colors: {}, status: ["git"], statusIn: "bar"}, wrong: ["fontSize"]});
    assert.deepEqual(settingsOf({fontSize: 1000, status: ["gti"], statusIn: "top"}).wrong, ["fontSize", "status", "statusIn"]);
    const colors = {"editor.background": "#123", "terminal.ansiRed": "#ff000080"};
    assert.deepEqual(settingsOf({colors}).settings.colors, colors);
    for (const colors of [["#123"], "#123", null, {"editor.background": "red"}]) assert.deepEqual(settingsOf({colors}).wrong, ["colors"]);
});

test("what the status may have is as in VS Code's setting", () => {
    const {properties} = JSON.parse(readFileSync(new URL("../../vscode/package.json", import.meta.url), "utf8")).contributes.configuration;
    const {items} = properties["raggedyConsole.prompt"];
    assert.ok(SETTINGS.status.valid(items.enum));
});
