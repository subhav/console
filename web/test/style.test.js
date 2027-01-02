// Run with: node --test   (no build step here either)
import {test} from "node:test";
import assert from "node:assert/strict";
import {styleToCSS, linkTarget} from "../src/console/style.js";

test("styles as CSS", () => {
    assert.equal(styleToCSS(undefined), "");
    assert.equal(styleToCSS({fg: "1", bold: true}), "color:var(--ansi-1);font-weight:bold");
    assert.equal(styleToCSS({fg: "208"}), "color:rgb(255, 135, 0)");
    assert.equal(styleToCSS({fg: "#010203", bg: "240"}), "color:#010203;background:rgb(88, 88, 88)");
    assert.equal(styleToCSS({inverse: true}), "color:var(--bg);background:var(--fg)");
    assert.equal(styleToCSS({link: "https://a.test/"}), "");
});

test("only safe links open", () => {
    assert.deepEqual(linkTarget("https://example.com/x"), {kind: "web", href: "https://example.com/x"});
    assert.deepEqual(linkTarget("mailto:a@b.test"), {kind: "web", href: "mailto:a@b.test"});
    assert.deepEqual(linkTarget("file://host/a%20b.txt"), {kind: "file", href: "file://host/a%20b.txt"});
    assert.equal(linkTarget("javascript:alert(1)"), null);
    assert.equal(linkTarget("ftp://a.test/"), null);
    assert.equal(linkTarget("not a url"), null);
});
