// Run with: node --test   (no build step here either)
import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Renderer, renderANSI, styleToCSS, linkTarget} from "../src/ansi.js";

/** @param {import("../src/ansi.js").Line[]} lines */
const join = (lines) => lines.map((l) => l.map((sp) => sp.text).join("")).join("\n");
/** @param {string} s */
const text = (s) => join(renderANSI(s));

// The fixtures are shared with the server's renderer (internal/lines).
const fixtures = JSON.parse(readFileSync(new URL("../../internal/lines/testdata/render.json", import.meta.url), "utf8"));

test("fixtures", () => {
    for (const {name, input, lines} of fixtures) {
        const got = renderANSI(input).map((l) => l.map((s) => (Object.keys(s.style).length ? s : {text: s.text})));
        assert.deepEqual(got, lines, name);
    }
});

test("styles as CSS", () => {
    const [line] = renderANSI("\x1b[1;31merr\x1b[0m ok \x1b[38;5;208mo\x1b[38;2;1;2;3mx\x1b[48;5;240my");
    assert.deepEqual(line.map((s) => styleToCSS(s.style)), [
        "color:var(--ansi-1);font-weight:bold", "", "color:rgb(255, 135, 0)", "color:#010203",
        "color:#010203;background:rgb(88, 88, 88)",
    ]);
});

test("writes split anywhere give the same result", () => {
    const input = "a\x1b[1;31mred\x1b[0m\r\n10%\r100%\x1b]0;t\x07\r\n世界 é\r\n\x1b[1A\x1b[2Kx\r\n";
    const whole = text(input);
    for (let i = 1; i < input.length; i++) {
        const r = new Renderer(Infinity);
        r.write(input.slice(0, i));
        r.write(input.slice(i));
        assert.equal(join([...r.takeFinal(), ...r.liveLines()]), whole, `split at ${i}`);
    }
});

test("lines above the live rows become final", () => {
    const r = new Renderer(3);
    r.write("1\r\n2\r\n3\r\n4\r\n5");
    assert.equal(join(r.takeFinal()), "1\n2");
    assert.equal(join(r.liveLines()), "3\n4\n5");
    assert.equal(join(r.takeFinal()), "", "final lines are returned once");
    // The cursor can't move above the live lines, like a terminal's screen.
    r.write("\x1b[10A\rX");
    assert.equal(join(r.liveLines()), "X\n4\n5");
});

test("a long output is linear", () => {
    const r = new Renderer(24);
    const line = "some output line \x1b[32mok\x1b[0m\r\n";
    const start = performance.now();
    let finals = 0;
    for (let i = 0; i < 100_000; i++) {
        r.write(line);
        if (i % 100 === 0) finals += r.takeFinal().length;
    }
    finals += r.takeFinal().length;
    assert.equal(finals + r.liveLines().length, 100_000);
    assert.ok(performance.now() - start < 2000, "100k lines in under 2s");
});

test("atPrompt: cursor at the end of a partial last line", () => {
    const at = (/** @type {string} */ text) => {
        const r = new Renderer(24);
        r.write(text);
        return r.atPrompt();
    };
    assert.equal(at("Name: "), true);
    assert.equal(at("done\n"), false);
    assert.equal(at(""), false);
    assert.equal(at("\x1b[1;35m>>> \x1b[0m"), true);
    assert.equal(at("abc\b"), false); // cursor moved back: typing would overwrite
    assert.equal(at("one\ntwo\x1b[Aup"), false); // cursor not on the last line
});

test("a hyperlink split across writes", () => {
    const r = new Renderer(Infinity);
    r.write("\x1b]8;;https://a.t");
    r.write("est/\x1b");
    r.write("\\x\x1b]8;;\x1b\\y\n");
    const [line] = r.liveLines();
    assert.deepEqual(line.map((s) => [s.text, s.style.link]), [["x", "https://a.test/"], ["y", undefined]]);
});

test("only safe links open", () => {
    assert.deepEqual(linkTarget("https://example.com/x"), {kind: "web", href: "https://example.com/x"});
    assert.deepEqual(linkTarget("mailto:a@b.test"), {kind: "web", href: "mailto:a@b.test"});
    assert.deepEqual(linkTarget("file://host/a%20b.txt"), {kind: "file", href: "file://host/a%20b.txt"});
    assert.equal(linkTarget("javascript:alert(1)"), null);
    assert.equal(linkTarget("not a url"), null);
});


test("split: the cursor's line goes on in a new renderer", () => {
    const r = new Renderer(24);
    r.write("Reading lists\r\nDone\r\nContinue? [Y/n] ");
    const rest = r.split();
    assert.equal(join([...r.takeFinal(), ...r.liveLines()]), "Reading lists\nDone");
    rest.write("y\r\nok\r\n");
    assert.equal(join([...rest.takeFinal(), ...rest.liveLines()]), "Continue? [Y/n] y\nok");
});
