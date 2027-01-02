import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {SETTINGS, settingsOf} from "../src/app/settings.js";

const ALL = ["git", "jj", "venv", "conda", "nix", "container"];

test("settings are the file's, and as usual where it doesn't say, or can't be right", () => {
    const {settings: usual, wrong} = settingsOf({});
    assert.deepEqual(wrong, []);
    assert.equal(usual.fontSize, 13);
    assert.deepEqual(usual.status, ALL);
    assert.deepEqual(settingsOf({font: "Hack", fontSize: "15", status: ["git"], later: 1}), {settings: {...usual, font: "Hack", status: ["git"]}, wrong: ["fontSize"]});
    const set = {lineSpacing: 1.2, appearance: "dark", alwaysShowTabBar: true, openFiles: "editor", keepSessions: "remote", shell: "fish", folder: "~/src", keepOutput: 8, keepClosed: 10};
    assert.deepEqual(settingsOf(set), {settings: {...usual, ...set}, wrong: []});
    const not = {lineSpacing: 0.5, appearance: "", alwaysShowTabBar: "yes", openFiles: "vim", keepSessions: true, shell: 1, folder: null, keepOutput: 0, keepClosed: 1.5};
    assert.deepEqual(settingsOf(not), {settings: usual, wrong: Object.keys(not)});
    assert.deepEqual(settingsOf({fontSize: 1000, status: ["gti"], statusIn: "top"}).wrong, ["fontSize", "status", "statusIn"]);
    const colors = {"editor.background": "#123", "terminal.ansiRed": "#ff000080"};
    assert.deepEqual(settingsOf({colors}).settings.colors, colors);
    assert.deepEqual(settingsOf({hostColors: {prod: "red"}}).wrong, []);
    assert.deepEqual(settingsOf({hostColors: {prod: "#f00"}}).wrong, ["hostColors"]);
    for (const colors of [["#123"], "#123", null, {"editor.background": "red"}]) assert.deepEqual(settingsOf({colors}).wrong, ["colors"]);
});

test("those that VS Code's extension has too may be the same there", () => {
    const {properties} = JSON.parse(readFileSync(new URL("../../vscode/package.json", import.meta.url), "utf8")).contributes.configuration;
    const {items} = properties["raggedyConsole.prompt"];
    assert.ok(SETTINGS.status.valid(items.enum));
    const keep = properties["raggedyConsole.keepSessions"];
    assert.ok(keep.enum.every(SETTINGS.keepSessions.valid));
    assert.equal(keep.default, SETTINGS.keepSessions.usual);
});

// The app's own test (settings_test.go) has the same examples.
test("those the app goes by, it takes to be the same", () => {
    const usual = settingsOf({}).settings;
    for (const {set, app, wrong} of JSON.parse(readFileSync(new URL("shared/settings.json", import.meta.url), "utf8"))) {
        const got = settingsOf(set);
        assert.deepEqual(got.wrong.toSorted(), wrong.toSorted());
        for (const name of /** @type {const} */ (["appearance", "host", "keepSessions", "experiments", "phoneAddress", "shell", "folder", "keepOutput", "keepClosed", "shortcuts"])) {
            assert.deepEqual(got.settings[name], app[name] ?? usual[name], name);
        }
    }
});
