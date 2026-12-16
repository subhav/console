// Run with: node --test   (no build step here either)
import {test} from "node:test";
import assert from "node:assert/strict";
import {Renderer, renderANSI, styleToCSS} from "../src/ansi.js";

/** @param {import("../src/ansi.js").Line[]} lines */
const join = (lines) => lines.map((l) => l.map((sp) => sp.text).join("")).join("\n");
/** @param {string} s */
const text = (s) => join(renderANSI(s));

test("CRLF and plain text", () => {
    assert.equal(text("a\r\nb\r\n"), "a\nb");
    assert.equal(text("a\r\n\r\nb"), "a\n\nb");
});

test("carriage return overwrites (progress bars)", () => {
    assert.equal(text("10%\r50%\r100%\r\n"), "100%");
    assert.equal(text("downloading...\rdone\x1b[K\r\n"), "done");
});

test("backspace and tabs", () => {
    assert.equal(text("ab\bc"), "ac");
    assert.equal(text("a\tb"), "a       b");
});

test("cursor up redraws earlier lines", () => {
    assert.equal(text("1: 0%\r\n2: 0%\r\n\x1b[2A\r1: 50%\r\n2: 75%\r\n"), "1: 50%\n2: 75%");
});

test("colors and styles", () => {
    const [line] = renderANSI("\x1b[1;31merr\x1b[0m ok \x1b[38;5;208mo\x1b[38;2;1;2;3mx\x1b[m");
    assert.deepEqual(line.map((s) => [s.text, styleToCSS(s.style)]), [
        ["err", "color:var(--ansi-1);font-weight:bold"],
        [" ok ", ""],
        ["o", "color:rgb(255, 135, 0)"],
        ["x", "color:rgb(1, 2, 3)"],
    ]);
});

test("unsupported sequences are dropped, not shown", () => {
    assert.equal(text("\x1b]0;title\x07\x1b[?25lhi\x1b[?25h\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\"), "hilink");
    assert.equal(text("\x1b]0;unterminated\x1b[1mbold"), "bold");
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
