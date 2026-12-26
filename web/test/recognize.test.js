import {test} from "node:test";
import assert from "node:assert/strict";
import {recognize, annotate} from "../src/recognize.js";

/**
 * The line with its marked parts bracketed, as part[text].
 * @param {string} text
 */
function shown(text) {
    const found = recognize(text);
    if (!found.kind) return null;
    let out = "";
    let at = 0;
    for (const m of found.marks.filter((m) => m.part)) {
        out += `${text.slice(at, m.start)}${m.part}[${text.slice(m.start, m.end)}]`;
        at = m.end;
    }
    return {level: found.level, text: out + text.slice(at)};
}

test("the log package", () => {
    assert.deepEqual(shown("2026/12/17 19:20:01 Open http://localhost:8080"),
        {level: null, text: "time[2026/12/17 19:20:01] Open http://localhost:8080"});
    assert.deepEqual(shown("2026/12/17 19:20:01 main.go:82: Open http://x"),
        {level: null, text: "time[2026/12/17 19:20:01] source[main.go:82]: Open http://x"});
    assert.deepEqual(shown("19:20:01.123456 /a/b/app.go:9: hi"),
        {level: null, text: "time[19:20:01.123456] source[/a/b/app.go:9]: hi"});
});

test("slog's default handler", () => {
    assert.deepEqual(shown("2026/12/17 19:20:01 WARN disk low free=10MB path=/var"),
        {level: "warn", text: "time[2026/12/17 19:20:01] level[WARN] disk low key[free=]10MB key[path=]/var"});
    // a = in the message isn't an attribute unless the rest are too
    assert.deepEqual(shown("2026/12/17 19:20:01 INFO set a=b then c n=1"),
        {level: "info", text: "time[2026/12/17 19:20:01] level[INFO] set a=b then c key[n=]1"});
    assert.equal(shown("2026/12/17 19:20:01 ERROR+2 boom")?.level, "error");
    assert.equal(shown("2026/12/17 19:20:01 INFO+4 hm")?.level, "warn");
    assert.equal(shown("2026/12/17 19:20:01 DEBUG-1 x")?.level, "debug");
});

test("slog.TextHandler", () => {
    assert.deepEqual(shown('time=2026-12-17T19:20:01.123-08:00 level=ERROR msg="it broke" err="no such file"'),
        {level: "error", text: 'key[time=]time[2026-12-17T19:20:01.123-08:00] key[level=]level[ERROR] key[msg=]"it broke" key[err=]"no such file"'});
    assert.equal(shown("level=DEBUG msg=hi")?.level, "debug");
    assert.equal(shown("level=LOUD msg=hi"), null);
    assert.equal(shown("level=constructor msg=hi"), null);
});

test("slog.JSONHandler", () => {
    assert.equal(shown('{"time":"2026-12-17T19:20:01Z","level":"WARN","msg":"slow","ms":900}')?.level, "warn");
    assert.equal(shown('{"level":"INFO"}'), null);
    assert.equal(shown('{"level":"INFO", "msg": broken'), null);
});

test("other logfmt and JSON logs", () => {
    assert.equal(shown('time="2026-12-22T10:00:00Z" level=warning msg="slow"')?.level, "warn");
    assert.equal(shown("ts=2026-12-22T10:00:00Z caller=main.go:3 level=info msg=up")?.level, "info");
    assert.equal(shown("run with level=info to see more"), null);
    assert.equal(shown('{"level":50,"time":1766397600000,"msg":"lost"}')?.level, "error");
    assert.equal(shown('{"level":"warning","message":"slow"}')?.level, "warn");
});

/**
 * A line, or plain text, with what's recognized in it.
 * @param {string | import("../src/style.js").Line} s
 * @param {string} [dir]
 */
function annotated(s, dir = "") {
    const line = typeof s === "string" ? [{text: s}] : s;
    return annotate(line, recognize(line.map((sp) => sp.text).join(""), {dir}).marks);
}

test("URLs in plain text become links", () => {
    /** @param {string} s */
    const links = (s) => annotated(s).filter((p) => p.span.style?.link).map((p) => [p.span.text, p.span.style?.link]);
    assert.deepEqual(links("see https://example.com/a?b=1#c."), [["https://example.com/a?b=1#c", "https://example.com/a?b=1#c"]]);
    // Enclosing brackets aren't part of it; its own are.
    assert.deepEqual(links("(https://en.wikipedia.org/wiki/Fish_(shell))"),
        [["https://en.wikipedia.org/wiki/Fish_(shell)", "https://en.wikipedia.org/wiki/Fish_(shell)"]]);
    assert.deepEqual(links("<http://a.b/c>, 'file:///tmp/x'"), [["http://a.b/c", "http://a.b/c"], ["file:///tmp/x", "file:///tmp/x"]]);
    // Across styles, each piece keeps its style and gets the link.
    const styled = [{text: "go "}, {text: "https://x.org", style: {bold: true}}, {text: "/y now"}];
    assert.deepEqual(annotated(styled).map((p) => [p.span.text, p.span.style?.bold ?? false, p.span.style?.link ?? null]), [
        ["go ", false, null], ["https://x.org", true, "https://x.org/y"], ["/y", false, "https://x.org/y"], [" now", false, null]]);
    // Nothing to find, or a scheme alone, or a program's own link: as it was.
    assert.deepEqual(annotated("no links here").map((p) => p.span), [{text: "no links here"}]);
    assert.deepEqual(links("https://"), []);
    assert.deepEqual(links([{text: "https://shown.example", style: {link: "https://own.example"}}]), [["https://shown.example", "https://own.example"]]);
});

test("a line's parts and links together", () => {
    const pieces = annotated("2026/12/17 19:20:01 main.go:82: Open http://x.org/a").map((p) => [p.span.text, p.parts.join(","), p.span.style?.link ?? null]);
    assert.deepEqual(pieces, [
        ["2026/12/17 19:20:01", "time", null], [" ", "", null], ["main.go:82", "source", null], [": Open ", "", null], ["http://x.org/a", "", "http://x.org/a"]]);
});
