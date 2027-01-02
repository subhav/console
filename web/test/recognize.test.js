import {test} from "node:test";
import assert from "node:assert/strict";
import {recognize, annotate} from "../src/console/recognize.js";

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

test("lines that start with a level", () => {
    assert.deepEqual(shown("hint: Updates were rejected"), {level: "info", text: "level[hint]: Updates were rejected"});
    assert.deepEqual(shown("fatal: not a git repository"), {level: "error", text: "level[fatal]: not a git repository"});
    assert.deepEqual(shown("warning[E0001]: unused variable"), {level: "warn", text: "level[warning][E0001]: unused variable"});
    assert.deepEqual(shown("Error: Cannot find module 'x'"), {level: "error", text: "level[Error]: Cannot find module 'x'"});
    assert.deepEqual(shown("main.c:3:5: warning: unused x"), {level: "warn", text: "source[main.c:3:5]: level[warning]: unused x"});
    assert.deepEqual(shown("src/a.ts(3,5): error TS2322: Type"), {level: "error", text: "source[src/a.ts(3,5)]: level[error] TS2322: Type"});
    assert.deepEqual(shown("npm WARN deprecated x@1"), {level: "warn", text: "npm level[WARN] deprecated x@1"});
    assert.deepEqual(shown("npm ERR! code E404"), {level: "error", text: "npm level[ERR!] code E404"});
});

test("other loggers, with a time then a level", () => {
    for (const [line, level, text] of [
        ["2026-12-22 10:00:00,123 - app.db - ERROR - lost", "error", "time[2026-12-22 10:00:00,123] - app.db - level[ERROR] - lost"],
        ["2026-12-22 10:00:00,123 WARNING app: slow", "warn", "time[2026-12-22 10:00:00,123] level[WARNING] app: slow"],
        ["[2026-12-22T10:00:00Z INFO  app::db] up", "info", "[time[2026-12-22T10:00:00Z] level[INFO]  app::db] up"],
        ["2026-12-22T10:00:00.123456Z DEBUG app: x=1", "debug", "time[2026-12-22T10:00:00.123456Z] level[DEBUG] app: x=1"],
        ["10:00:00.123 [main] ERROR c.e.App - lost", "error", "time[10:00:00.123] [main] level[ERROR] c.e.App - lost"],
        ["[2026-12-22 10:00:00] [INFO] up", "info", "[time[2026-12-22 10:00:00]] [level[INFO]] up"],
        ["2026/12/22 10:00:00 [error] 12#12: *1 open() failed", "error", "time[2026/12/22 10:00:00] [level[error]] 12#12: *1 open() failed"],
    ]) assert.deepEqual(shown(line), {level, text});
    // Not a level: a word of the message.
    assert.equal(shown("10:00:00 no error here")?.level ?? null, null);
    // Nor slow, on what nearly matches.
    const start = performance.now();
    recognize(`10:00:00 ${"-".repeat(4000)}`);
    recognize(`10:00:00 ${"a-".repeat(2000)}`);
    assert.ok(performance.now() - start < 200);
});

test("klog, syslog and access logs", () => {
    assert.deepEqual(shown("E1222 10:00:00.123456      12 main.go:3] lost"),
        {level: "error", text: "level[E]time[1222 10:00:00.123456]      12 source[main.go:3]] lost"});
    assert.deepEqual(shown("Dec 22 10:00:00 web1 sshd[123]: Accepted key"),
        {level: null, text: "time[Dec 22 10:00:00] source[web1 sshd[123]]: Accepted key"});
    assert.deepEqual(shown('127.0.0.1 - - [22/Dec/2026 10:00:00] "GET / HTTP/1.1" 200 -'),
        {level: null, text: '127.0.0.1 - - [time[22/Dec/2026 10:00:00]] "GET / HTTP/1.1" 200 -'});
    assert.deepEqual(shown('::1 - ann [22/Dec/2026:10:00:00 +0000] "GET /x HTTP/1.1" 502 0 "-"'),
        {level: "error", text: '::1 - ann [time[22/Dec/2026:10:00:00 +0000]] "GET /x HTTP/1.1" level[502] 0 "-"'});
});

test("other logfmt and JSON logs", () => {
    assert.equal(shown('time="2026-12-22T10:00:00Z" level=warning msg="slow"')?.level, "warn");
    assert.equal(shown("ts=2026-12-22T10:00:00Z caller=main.go:3 level=info msg=up")?.level, "info");
    assert.equal(shown("run with level=info to see more"), null);
    assert.equal(shown('{"level":50,"time":1766397600000,"msg":"lost"}')?.level, "error");
    assert.equal(shown('{"level":"warning","message":"slow"}')?.level, "warn");
});

test("test results", () => {
    for (const [line, level, text] of [
        ["--- FAIL: TestX (0.00s)", "error", "--- level[FAIL]: TestX (0.00s)"],
        ["    --- PASS: TestX/a (0.00s)", null, "    --- pass[PASS]: TestX/a (0.00s)"],
        ["FAIL\texample.com/x\t0.1s", "error", "level[FAIL]\texample.com/x\t0.1s"],
        ["ok  \texample.com/x\t0.1s", null, "pass[ok]  \texample.com/x\t0.1s"],
        ["not ok 2 - adds", "error", "level[not ok] 2 - adds"],
        ["ok 1 - adds", null, "pass[ok] 1 - adds"],
        ["test db::opens ... FAILED", "error", "test db::opens ... level[FAILED]"],
        ["test db::opens ... ok", null, "test db::opens ... pass[ok]"],
        ["FAILED tests/test_a.py::test_x - assert 1 == 2", "error", "level[FAILED] tests/test_a.py::test_x - assert 1 == 2"],
    ]) assert.deepEqual(shown(line), {level, text});
    assert.equal(shown("not ok 3 - later # TODO")?.level ?? null, null);
    assert.equal(shown("ok then"), null);
});

test("what a program died of, and more levels", () => {
    assert.deepEqual(shown("ValueError: bad"), {level: "error", text: "level[ValueError]: bad"});
    assert.deepEqual(shown("Caused by: java.io.IOException: gone"), {level: "error", text: "Caused by: java.io.level[IOException]: gone"});
    assert.deepEqual(shown("[ERROR] build failed"), {level: "error", text: "[level[ERROR]] build failed"});
    assert.deepEqual(shown("WARNING:app.db:slow"), {level: "warn", text: "level[WARNING]:source[app.db]:slow"});
    assert.deepEqual(shown("ld: error: undefined symbol"), {level: "error", text: "source[ld]: level[error]: undefined symbol"});
    assert.equal(shown("The Error: is this"), null);
});

test("what certain tools say", () => {
    for (const [line, level, text] of [
        ["src/a.ts:3:5 - error TS2322: Type", "error", "source[src/a.ts:3:5] - level[error] TS2322: Type"],
        ["2026-12-23 01:35:13.939 UTC [188] ann@db ERROR:  syntax error", "error", "time[2026-12-23 01:35:13.939 UTC] [188] ann@db level[ERROR]:  syntax error"],
        ["2026-12-23 01:27:40.919 CET [71] LOG:  checkpoint starting", "info", "time[2026-12-23 01:27:40.919 CET] [71] level[LOG]:  checkpoint starting"],
        ["[    0.564759] EXT4-fs (vda): mounted", null, "[    time[0.564759]] EXT4-fs (vda): mounted"],
        ["E       AssertionError: assert 1 == 2", "error", "E       level[AssertionError]: assert 1 == 2"],
        ["panic: assignment to entry in nil map", "error", "level[panic]: assignment to entry in nil map"],
        ["thread 'main' (12) panicked at src/main.rs:2:17:", "error", "thread 'main' (12) level[panicked] at src/main.rs:2:17:"],
        ["make[1]: *** [Makefile:3: x] Error 1", "error", "make[1]: level[***] [Makefile:3: x] Error 1"],
        ["CMake Warning at CMakeLists.txt:3 (message):", "warn", "CMake level[Warning] at CMakeLists.txt:3 (message):"],
        ["PHP Fatal error:  Uncaught Exception: x", "error", "PHP level[Fatal error]:  Uncaught Exception: x"],
    ]) assert.deepEqual(shown(line), {level, text});
    assert.equal(shown("make: Nothing to be done for 'all'."), null);
    assert.equal(shown("make love, not war"), null);
});

test("not a log record", () => {
    assert.equal(shown("errors: 0"), null);
    assert.equal(shown("the error: was here"), null);
    assert.equal(shown("2026 was a year"), null);
    assert.equal(shown("12:00 lunch"), null);
    assert.equal(shown("total 48"), null);
    assert.equal(shown("level up"), null);
});

/**
 * A line, or plain text, with what's recognized in it.
 * @param {string | import("../src/console/style.js").Line} s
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

test("file locations link to the file at the line", () => {
    /** @param {string} s @param {string} [dir] */
    const links = (s, dir = "/home/u/proj") => recognize(s, {dir}).marks.filter((m) => m.link).map((m) => [s.slice(m.start, m.end), m.link]);
    assert.deepEqual(links("./main.go:12:5: undefined: x"), [["./main.go:12:5", "file:///home/u/proj/main.go#12:5"]]);
    assert.deepEqual(links("src/a b.js:3:const x"), [["b.js:3", "file:///home/u/proj/b.js#3"]]);
    assert.deepEqual(links("\t/usr/lib/go/src/runtime/panic.go:770 +0x132"), [["/usr/lib/go/src/runtime/panic.go:770", "file:///usr/lib/go/src/runtime/panic.go#770"]]);
    assert.deepEqual(links("    at Object.<anonymous> (../app/index.js:12:5)"), [["../app/index.js:12:5", "file:///home/u/app/index.js#12:5"]]);
    assert.deepEqual(links("my dir/a.txt:1"), [["dir/a.txt:1", "file:///home/u/proj/dir/a.txt#1"]]);
    // Not files: times, ports, versions, URLs (which are links of their own).
    assert.deepEqual(links("at 10:30:00, localhost:8080 and 127.0.0.1:22, v1.2:3"), []);
    assert.deepEqual(links("see http://x.org/a.js:12 now"), [["http://x.org/a.js:12", "http://x.org/a.js:12"]]);
    // Relative paths need a directory to be in.
    assert.deepEqual(links("main.go:1", ""), []);
});

test("a log record's source is a link too", () => {
    const pieces = annotated("main.c:3:5: warning: unused x", "/src").map((p) => [p.span.text, p.parts.join(","), p.span.style?.link ?? null]);
    assert.deepEqual(pieces.slice(0, 2), [["main.c:3:5", "source", "file:///src/main.c#3:5"], [": ", "", null]]);
});

test("the console's own lines of fish's stack traces are quieter", () => {
    const quiet = (/** @type {string} */ s) => recognize(s).level === "debug";
    for (const s of [
        "/tmp/console-3002937306/server.fish (line 2): ",
        "in function '__rc_run'",
        "in function '__rc_run' with arguments 'x'",
        "\tcalled on line 205 of file /tmp/console-3002937306/server.fish",
        "        called on line 205 of file /tmp/console-3002937306/server.fish",
    ]) assert.ok(quiet(s), s);
    for (const s of [
        "fish: Unknown command: asdf",
        "^~~^",
        "in function 'mine'",
        "\tcalled on line 3 of file /home/u/.config/fish/functions/mine.fish",
        "/tmp/console-3002937306/server.fish (line 2): No matches for wildcard '*.x'.",
        "/home/u/console/internal/shell/server.fish",
        "function __rc_run -S",
    ]) assert.ok(!quiet(s), s);
});

test("locations as tracebacks, tsc and shells write them", () => {
    const links = (text) => recognize(text, {dir: "/w"}).marks.filter((m) => m.link).map((m) => [text.slice(m.start, m.end), m.link]);
    assert.deepEqual(links('  File "app/my db.py", line 12, in connect'), [['app/my db.py", line 12', "file:///w/app/my%20db.py#12"]]);
    assert.deepEqual(links('  File "<stdin>", line 1, in <module>'), []);
    assert.deepEqual(links("src/a.ts(3,5): error TS2322: Type"), [["src/a.ts(3,5)", "file:///w/src/a.ts#3:5"]]);
    assert.deepEqual(links("./build.sh: line 3: nope: command not found"), [["./build.sh: line 3", "file:///w/build.sh#3"]]);
    assert.deepEqual(links("bash: line 1: nope: command not found"), []);
    assert.deepEqual(links("f(1,2)"), []);
    // Perl, PHP, make and BuildKit.
    assert.deepEqual(links("Died at lib/a.pl line 7."), [["lib/a.pl line 7", "file:///w/lib/a.pl#7"]]);
    assert.deepEqual(links("  thrown in /srv/e.php on line 12"), [["/srv/e.php on line 12", "file:///srv/e.php#12"]]);
    assert.deepEqual(links("make: *** [Makefile:3: x] Error 1"), [["Makefile:3", "file:///w/Makefile#3"]]);
    assert.deepEqual(links("Dockerfile:12"), [["Dockerfile:12", "file:///w/Dockerfile#12"]]);
    assert.deepEqual(links("on line 3, the last line 4"), []);
    // A host and its port; but a name that could be a file's is one.
    assert.deepEqual(links("* Host registry.npmjs.org:443 was resolved, not example.com:80"), []);
    assert.deepEqual(links("notes.org:12"), [["notes.org:12", "file:///w/notes.org#12"]]);
    // Java doesn't say which directory.
    assert.deepEqual(links("\tat java.base/java.lang.reflect.Method.invoke(Method.java:580)"), []);
});
