# Building main again

`prototype` has everything, working, but most of it was written by agents.
Before the console moves to github.com/raggedy/console, `main` starts over and
takes it in piece by piece, about 200 lines at a time: to understand the
architecture, to change what should change, and to test how the parts layer.

Nothing has been moved yet. The `claude/history` branch is a trial of the first
step below, in 22 commits, to try their size and order on.

## How

- Pieces come from `prototype`, and may change on the way in. Tests come with
  the code they're of.
- After each piece, merge `main` into `prototype`. Then
  `git diff main prototype` is what's left, and ends up empty, and nothing more
  is built on code that has been replaced.
- `prototype` is the default branch until `main` can stand on its own.
- The new repository starts with `main`, so its history is one that has been
  read.

## An order

There are about 28,700 lines without the tests (December 2026, after a cleanup
of all of it), so some 145 pieces. The packages import each other one way only,
so from the bottom up:

1. `internal/vt`, which imports none of the others, then `termios`, `lines`,
   `pager`, `readline` and `browse`: 1,700 lines.
2. `internal/shell` with bash only, enough to run a command from a test.
3. `session/protocol`, `session`, `server`, and a bare page.
4. The other shells, the rest of the page, the app, VS Code.

The last step tests the layers best: a shell should add its driver and its
`server.*` script, and touch little else. If it doesn't, fix that first.

The largest parts are `web/src` (10,000 lines), `internal/shell` (4,500, and
1,500 of shell scripts) and `cmd/console/app` (4,700, some 2,000 of it one
platform's or another's).

`notes/glossary.md` has the names of the parts.

## To change on the way

- **`shell.Session` becomes `shell.Shell`**, in step 2. It's one shell process and
  its terminal; it's called a session from when that was all there was. The
  session, with its commands and clients, is `session.Session`.

## What the trial found

- Step 2 divides well: without the other shells, only `driver.go`'s list of them
  changes. A shell's own driver methods should come in with it.
- Step 3's Go is better divided by feature than by package: one new event touches
  the shell, the protocol, the session and the page.
- The bare page doesn't divide yet: `console.js` and its scroller, selection and
  find bar need each other. A small type for what those need of the console
  would let them come first.

## To look out for

- GitHub's documentation says a workflow can be started by hand only if its file
  is on the default branch. The Mac test's could be, from a branch, but it had
  already run there on a push. A new repository may be stricter.
- The Go module's path is already the new repository's. Links to the source
  (`web/src/about.js`) aren't.
