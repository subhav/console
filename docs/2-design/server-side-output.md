Server-side output
==================

Status: built, differently in places. The server renders all output into
lines (`internal/lines`, parsing with `internal/vt`), live region and all,
and keeps them in memory, not spooled to disk: compactly (`lines.Store`), to
64 MiB for all commands, dropping the oldest lines first and saying so. The
client loads lines by range near the view, and find asks the server. Not
yet: saving whole output, regex search, and paged output kept as the rest
is. The proposal, as written, is after what's measured.

Measured
--------

In Chromium, on a computer with 4 cores, at first and after a pass over all of
it:

| | Before | After |
|---|---|---|
| `seq 1 10000000`: a session's memory | 238 MB | 65 MB |
| A line of 10 MB: time to show it | 40 s | 0.5 s |
| A line of 3 MB, over 3 s: sent to the page | 47 MB | 5 MB |
| After 300 commands: each new one takes | 136 ms | 27 ms |
| Reattaching to those 300 | 8 s | 1.3 s |

What keeps it so:

- Lines are kept in chunks (`lines.Store`), so they're neither copied as they
  grow nor as the first go; and a session collects its garbage often, as
  there's little for the collector to look through.
- A line has at most 4096 columns (`maxCol`). A longer one goes on in the next,
  and is marked so (`Style.Continues`), for the client to show and copy them
  as one. Else what's done for a line (it's sent whole each time it changes)
  is done for megabytes.
- What's sent at once is bounded in bytes as well as lines, and after a lot, the
  next waits longer.
- The client does nothing for each command there is, but only for those near the
  view, which it finds by halves; and a finished command's input is only text,
  not an editor.

The proposal
------------

Today the server passes each command's output through to the client and
keeps none of it. The client renders what arrives and, for long output,
keeps only the head and tail: the middle becomes "… N lines not shown …"
and is gone. The pager is the only output the server can still reach, and
only the part not read yet.

The idea: the server keeps every command's output, and the client shows a
window onto it.

What the server keeps
---------------------

- A spool per command (and stream), on disk, indexed by line, so any line
  range can be read back cheaply.
- Final lines, not raw bytes. Escapes, `\r` overwrites, backspace
  overstrike and cursor movement are interpreted once, on the server (it
  already has `internal/vt`), so the server and client agree on the text
  and on positions in it. Styles go along with the lines.
- A live region for the lines a program can still change (progress bars,
  the line with the cursor), which become final as it moves on.
- Paged output is the same spool: the pager's unread input is just the
  part not read yet.
- Limits on spool size per command and per session, after which output is
  dropped (and said to be) like today's omitted lines.

What the client does
--------------------

- Treats what it has rendered as a cache of the server's lines.
- Asks for line ranges as they're needed: expanding omitted output,
  scrolling into it, jumping to a match.
- Renders only lines near the view for very long output (virtualization),
  instead of all of the head and tail.

Search
------

- A server query: command range, query (plain smart-case, later regex),
  returning matches as positions (command, stream, line, column) and a
  total, up to a limit.
- The client highlights matches in lines it has, and fetches the lines
  around a match before jumping to it. Typing can highlight what's on
  screen at once and let the server's answer fill in the rest.
- Replaces today's two paths: the DOM walk in `web/src/find.js` and the
  pager search past the last match.

Also enables
------------

- Reloading or reconnecting without losing output.
- Copying or saving a command's whole output, including the omitted part.
- Commands that produce a firehose of output being paused like paged ones.

Open questions
--------------

- Column units: code points or UTF-16, and wide characters.
- Ordering stdout and stderr against each other in the spool.
- Where spools live, and when they're deleted (session end, size, age).
- How much of the vt rendering moves from client to server, and whether
  the live region is rendered by the server too.
