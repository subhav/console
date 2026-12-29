Server-side output
==================

Status: in use. The session, not the page, keeps what commands write. It
renders it into lines (`internal/lines`, parsing with `internal/vt`), and the
page is a view of them: it has only those near what's shown, and asks for the
rest. So output of any length can be scrolled, searched and copied, and is there
again after a reload or a lost connection.

How it works
------------

- A session is a list of commands, among them what the shell itself wrote between
  two, as the page has them. A command's output is a list of cells, each a run of
  output from one stream (`cmd/console/session/command.go`). Escapes, `\r`, backspaces and cursor
  movement are interpreted once, as it comes, so both sides agree on the text
  and on places in it.
- A line is final once the program can't change it. Till then it's one of the
  few live lines at the end, as on a terminal's screen: a progress bar, or the
  line with the cursor.
- The page is sent each cell, its final lines as they come and its live ones as
  they change, at most 60 times a second. Of what comes faster than it can be
  drawn it's sent the last, and asks for others, by range, if they're scrolled
  to, jumped to or copied.
- That's counted over all of a command's cells together, as a loop may start
  thousands. A loop's processes are told of with its output, not each at once: a
  page sent more than it can draw goes on drawing long after ^C. One can still
  be: `while :; do echo a; echo b >&2; done` starts a cell for every line, and
  no cell is skipped.
- All the lines kept are in memory, compactly (`lines.Store`), up to 64 MiB for
  a session. Past that the oldest go, and the page says so.
- Finding is a request to the session, which has every line. It answers with the
  lines that match and how often, up to 10,000 matches. The page marks those it
  has.
- A command knows nothing of pages: it says what changed since it was last asked,
  which the session sends to all of them, or for one that attaches, all it is.
- A page that attaches is sent the last 1000 commands, with the last 100 lines
  of each cell.
- Rows a program keeps at the bottom of the screen, as `apt` does for its
  progress bar, are a footer (`footer.go`): lines after the cells, but not a
  cell, as only the last cell can change. A program says which rows with a
  scroll region (`CSI top ; bottom r`) that ends above them. What it draws there
  goes to the footer, and all else to the cells, which know nothing of it. When
  it gives the rows back, their lines join the last cell, for it to erase or
  leave; if it ends without, they go. Finding and copying leave a footer out.
- A program on the full screen isn't lines. What it writes goes to the page as
  it is, for a terminal emulator there.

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

Not done
--------

- Saving a command's whole output to a file.
- Finding by regular expression, or what's across the parts of a line longer
  than 4096 columns.
- Lines on disk, for more than fit in memory. 64 MiB has been enough.
- Paged output that hasn't been read yet isn't kept, or found in: the pager has
  it, and the program writing it waits, as it would for `less`. Once that has
  ended, with no more than fits in the pager (1 MB), all of it is read.
