# Building main again

`prototype` has everything, working, but most of it was written by agents.
Before the console moves to github.com/raggedy/console, `main` starts over and
takes it in piece by piece, about 200 lines at a time: to understand the
architecture, to change what should change, and to test how the parts layer.

Nothing has been moved yet. The `claude/history` branch is all of it cut up
that way, in 296 commits from an empty repository, to review one by one or to
take pieces from. It ends in the same tree as `claude/prototype` (compare
`git rev-parse BRANCH^{tree}`), so what's tested on one, on a Mac say, holds for
the other. Keep it so: what changes in one goes into the other.

## How

- Pieces come from `prototype`, and may change on the way in. Tests come with
  the code they're of.
- After each piece, merge `main` into `prototype`. Then
  `git diff main prototype` is what's left, and ends up empty, and nothing more
  is built on code that has been replaced.
- `prototype` is the default branch until `main` can stand on its own.
- The new repository starts with `main`, so its history is one that has been
  read.

## The order

The packages import each other one way only, so from the bottom up:

1. `internal/vt`, which imports none of the others, then `termios`, `lines`,
   `pager`, `readline` and `browse`: 22 commits.
2. `internal/shell` with bash only, enough to run a command from a test, then
   the other shells, completion, history and prompts: 58.
3. `session/protocol`, `session` and `server`: 36.
4. `cmd/console` and the app, up to its windows on each platform: 34.
5. What terminals are expected to do (`conformance`), and the notes: 12.
6. The page: what it's vendored, then output, the editor, and the console, which
   is usable in a plain page before tabs, panels and the app's window: 119.
7. VS Code, then the page built into the program, and the rest of the notes: 15.

Every commit builds, and passes the tests it comes with. The browser's and VS
Code's tests are run on the end of it only.

76 of the commits are over 200 lines, 15 of them over 400. Most are one thing
that doesn't divide well: a shell's driver and its script, a platform's window, a
set of browser tests.

## What cutting it up found

- A shell adds its driver and its `server.*` script, and touches little else:
  only `driver.go`'s list of them.
- The Go is better divided by feature than by package: one new event touches the
  shell, the protocol, the session and the page.
- The page's scroller, selection and find bar needed all of `console.js`. Now
  each says what it needs of it, in a `Host` type, and comes before it.

## To look out for

- GitHub's documentation says a workflow can be started by hand only if its file
  is on the default branch. The Mac test's could be, from a branch, but it had
  already run there on a push. A new repository may be stricter.
- The Go module's path is already the new repository's. Links to the source
  (`web/src/about.js`) aren't.
