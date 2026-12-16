// Run with: node --test   (no build step here either)
import {test} from "node:test";
import assert from "node:assert/strict";
import {renderANSI, styleToCSS} from "../src/ansi.js";

/** @param {string} s */
const text = (s) => renderANSI(s).map((l) => l.map((sp) => sp.text).join("")).join("\n");

test("CRLF and plain text", () => {
    assert.equal(text("a\r\nb\r\n"), "a\nb\n");
});

test("carriage return overwrites (progress bars)", () => {
    assert.equal(text("10%\r50%\r100%\r\n"), "100%\n");
    assert.equal(text("downloading...\rdone\x1b[K\r\n"), "done\n");
});

test("backspace and tabs", () => {
    assert.equal(text("ab\bc"), "ac");
    assert.equal(text("a\tb"), "a       b");
});

test("cursor up redraws earlier lines", () => {
    assert.equal(text("1: 0%\r\n2: 0%\r\n\x1b[2A\r1: 50%\r\n2: 75%\r\n"), "1: 50%\n2: 75%\n");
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
});
