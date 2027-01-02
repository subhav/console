Recognizers
===========

Status: line and range recognizers are in use (`web/src/console/recognize.js`). The
ideas below aren't started.

Recognizers find what's in plain output by its shape, so the view can show
it for what it is. Today:

- Log records: Go's log and slog, Python's logging, Rust's tracing and
  env_logger, log4j's, nginx's and PostgreSQL's (a time, then a level), klog,
  syslog and journalctl, the kernel's (dmesg), web servers' access logs, logfmt, and JSON with a level (zap,
  pino). A level that isn't told, as in syslog, isn't guessed at.
- Diagnostics: lines that start with a level, or a file or program and a
  level; the exception or panic a program died of; and make's, CMake's and
  PHP's failures.
- Test results: go test, pytest, cargo, TAP.
- Links: URLs and file locations, as compilers, Python's tracebacks, shells,
  Perl and PHP write them. Not Java's stack frames, which name a file but
  not its directory.

Where they run
--------------

Today, on the client, each line as it's drawn. That's cheap, since only
lines that are drawn are looked at, and fits while a recognizer needs one
line and only changes how it looks.

They belong on the server once they need more:

- More than one line, or the whole output. The client only has the blocks
  of lines it loaded; the server sees every line in order as it becomes
  final.
- Questions about all of a command's output: jump to the next error, show
  only warnings, "3 errors" for a command. As with find, only the server has
  every line. A level is a byte per line in the store.
- The server's machine: whether a `path:line` names a file that exists.

Then the split is detection on the server (kind, level, marks, sent with the
lines), presentation on the client (`annotate` and drawing), and the client's
recognizers go rather than being kept as a copy.

What's recognized adds to the text and never replaces it: selection, copying
and find see the program's text.

So the console's own lines in fish's stack traces (`__rc_run`, `server.fish`),
there since our functions run the commands, are drawn quieter, and not
removed: they help find bugs of ours, and a wrong match loses nothing.

Ideas
-----

One line:

- Git: commit hashes, branches, diff `+`/`-` lines.
- IP addresses, `host:port`, emails, UUIDs, issue references
  (`owner/repo#123`).
- Sizes and durations (`1.2G`, `340ms`), comparable for sorting.
- Timestamps, epoch and ISO, in local time on hover.
- Colors (`#rrggbb`), with a swatch.
- Commands a tool suggests ("run `npm install`"): a click puts one in the
  editor.

A few lines:

- Stack traces (Go, Python, JS, Java): collapsed to a summary, each frame a
  link.
- Diffs: folding per file, lines as links.
- A compiler's diagnostic with its source and caret lines.
- Indented JSON or YAML: foldable.

Many lines:

- Tables: with separators written out (psql, Markdown), tab-separated, or
  aligned with spaces under a header (`ps`, `docker ps`, `kubectl get`,
  `df`). Not `ls`'s columns, which are a list. A sticky header, sorting,
  filtering, copying a column. Start with written-out separators: they're
  reliable.
- Repetition: the same line or block N times, collapsed.
- Sections (`Step 3/12`, `== Tests ==`): an outline to jump through.
- A summary of the levels found.

Better than recognizing: a program says what it prints, as our own tools
could (`show`), or as OSC 8 links do. The client draws either the same way.

Links and where they open
-------------------------

A link from output is a web URL or a file, with a line and column for a
location (`file:///a/b.go#12:5`). The page can't open files, so today it asks
the server, which opens them with the desktop's application, or with a line,
in an editor there. Where the server's desktop isn't the user's (over ssh, with no
display), the server reads the file instead (text, or a PNG, JPEG, GIF or WebP, up to 4 MB),
and the page shows it: in the side panel, or
from a browser's tab, in another.

So a link says what it points to, a file and a position or a URL, and where
the console is decides how to open it (`client.js`'s `Embedder`): the app, by
the server; the VS Code extension, in VS Code, at the line.
