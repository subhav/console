import {test} from "node:test";
import assert from "node:assert/strict";
import {recognize, annotate} from "../src/recognize.js";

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
