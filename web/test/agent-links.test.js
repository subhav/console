import {test} from "node:test";
import assert from "node:assert/strict";
import {codeLink, hrefLink} from "../src/agent-links.js";

const where = {dir: "/src", home: "/home/me", touched: ["/src/old/cache.go", "/src/cache/cache.go", "/src/Makefile"]};

test("code is a link if it's surely a file's name", () => {
    for (const [code, uri] of Object.entries({
        "web/app.js": "file:///src/web/app.js",
        "./web/../app.js:3": "file:///src/app.js#3",
        "main.go:12": "file:///src/main.go#12",
        "main.go:12:5": "file:///src/main.go#12:5",
        "main.go#L12-L20": "file:///src/main.go#12",
        "main.go:12-20": "file:///src/main.go#12",
        "~/notes/a.md": "file:///home/me/notes/a.md",
        "/etc/ssh/sshd.conf": "file:///etc/ssh/sshd.conf",
        // It has touched it: the last of the name, wherever that is.
        "cache.go": "file:///src/cache/cache.go",
        "cache.go:7": "file:///src/cache/cache.go#7",
        "old/cache.go": "file:///src/old/cache.go",
        "Makefile": "file:///src/Makefile",
    })) assert.equal(codeLink(code, where), uri, code);
    for (const code of ["os.Exit", "main.go", "origin/main", "text/plain", "go test ./...", "example.com:80", "a:12", "--flag", "x", ""]) assert.equal(codeLink(code, where), null, code);
});

test("a link that isn't to somewhere else is to a file", () => {
    for (const [href, uri] of Object.entries({
        "src/a%20b": "file:///src/src/a%20b",
        "main.go:12": "file:///src/main.go#12",
        "main.go#L12": "file:///src/main.go#12",
        "file:///etc/hosts": "file:///etc/hosts",
        "file:///etc/hosts#4": "file:///etc/hosts#4",
        "100%.txt": "file:///src/100%25.txt",
    })) assert.equal(hrefLink(href, where), uri, href);
    for (const href of ["https://example.com/", "mailto:me@example.com", "javascript:alert(1)", "//example.com/a", "#usage", ""]) assert.equal(hrefLink(href, where), null, href);
});
