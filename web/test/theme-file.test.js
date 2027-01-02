import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {parseTheme, variablesOf} from "../src/app/theme-file.js";

test("a theme's file may have comments, and commas at the ends of lists", () => {
    assert.deepEqual(parseTheme(`{
        // A comment, /* and another */
        "a": "// not one, /* nor this */ \\" ,}", /* over
        lines */ "b": [1, 2,], // "c": 3
    }`), {a: "// not one, /* nor this */ \" ,}", b: [1, 2]});
    assert.throws(() => parseTheme("{colors}"), SyntaxError);
});

test("a theme's colors have VS Code's names, and the user's own are over them", () => {
    const colors = {"editor.background": "#fff", "terminal.ansiRed": "#f00", "input.border": "default", "button.border": null};
    assert.deepEqual(variablesOf({colors}, {"editor.background": "#eee"}), {"--color-editor-background": "#eee", "--color-terminal-ansiRed": "#f00"});
    assert.deepEqual(variablesOf({}), {});
});

test("syntax is by the rule for the most of a scope, and the last of those", () => {
    const rule = (/** @type {string | string[]} */ scope, /** @type {string} */ foreground) => ({scope, settings: {foreground}});
    const of = variablesOf({tokenColors: [
        {settings: {foreground: "#000"}}, rule("keyword.control", "#111"), rule(["keyword", "string, comment"], "#222"),
        rule("string", "#333"), rule("str", "#444"), rule("string.quoted meta.x", "#555"), {scope: "comment", settings: {}},
    ]});
    assert.deepEqual([of["--syn-keyword"], of["--syn-string"], of["--syn-comment"], of["--syn-number"]], ["#111", "#333", "#222", "var(--fg)"]);
});

test("the console's own themes have what it shows", () => {
    for (const name of ["Monokai", "Solarized Light", "Solarized Dark"]) {
        const of = variablesOf(parseTheme(readFileSync(new URL(`../static/themes/${name}.json`, import.meta.url), "utf8")));
        for (const color of ["--color-editor-background", "--color-editor-foreground", "--syn-keyword", "--syn-string", "--syn-comment"]) assert.match(of[color] ?? "", /^#/, `${name}: ${color}`);
    }
});
