# Working on the console

A GUI for a shell: a notebook of commands. To users it's "a terminal that works
like a notebook". It isn't a terminal emulator: don't call it one.
`README.md` lists its parts; `notes/` says how they work, and why.
`notes/glossary.md` says what its words mean: use those, and only so.

## Design decisions

Settled, and easy to undo by accident:

- A command is sent to the shell whole, even a malformed one. We don't emulate
  the shell's side of a terminal, or readline's continuation prompts.
- A command's stderr is a pipe, not a terminal, so it can be told from stdout.
  Some programs do less for it; see `notes/stderr.md`.
- Only a command's own output can take over as a full screen, as vim's does. The
  shell itself is never drawn that way.
- A session knows only its own shell. What's about the host, or other
  sessions, is asked of the host's connection.
- A console has one CodeMirror editor, the prompt. Past commands are plain text.
- The console looks the same on every platform, but for its fonts and colors.
  Only the window around it is native.
- `web/` has no build step: it's JavaScript as served, with types in JSDoc.

## Code

- The plain code that joins things, as settings, menus and windows are, is to be simple
  before it's fast or clever. Each layer does one thing. What's shown is drawn from the state,
  by its template, and an event changes the state: don't reach into the page to update it.
- A name says what a thing is or does, in the words a reader would look for: `parsePlace`,
  not `placeOf`. A comment is a plain sentence that makes sense without reading the code.
- Idiomatic Go.
- Simple logic, and a real fix rather than another layer on top.
- When a command someone runs in the console (`top`, `dialog`, `python`)
  misbehaves, find what's general about it. Don't detect that command by name,
  or keep state just for it.
- Use what the browser, the platform or Wails already has. What an older web view lacks is for a
  polyfill to add, not a reason to do without (the baseline is in `notes/window.md`).
- What's general goes in shared code; a shell's own ways, in its driver and
  `server.*` script; a system's, in a file for it (`_linux.go`, `wsl.go`); a
  platform's look, in its style sheet. The console element
  (`web/src/console/console.js`) knows nothing of the app's windows or menus.
- Model a thing the same way in Go and in TypeScript's types.
- The common case is a Linux server, over ssh.
- The Go module's path is known to be wrong. Leave it.

## Interface

- Follow each platform's own conventions, in CSS where possible.
- What someone can do is an action (`web/src/app/actions.js`), so that menus, the
  palette and keys share it.
- A dialog that only tells is `showInfo` (`web/src/ui/dialog.js`): give it a title
  and contents, and it's laid out and closed as the platform's are.
- American spelling.

## Checking

- `README.md` has the commands. Run the end-to-end tests with `SHELL=/bin/bash`.
- Add tests for what could break again, not for every command you tried.
- What a shell does is tested by transcripts, `internal/shell/testdata/*.txt`:
  `transcript_test.go` has the format. What needs more than that is in Go.
- Look at a change to the interface, in each platform's style.
- Say what you couldn't try, such as a Mac, a real window or a trackpad.

## Branches

- `prototype` has everything, working. It moves only when its owner says so.
- Work goes on `claude/prototype`, and is pushed there.
- `claude/experiments` has what's being tried, on top of `claude/prototype`, each
  behind a setting that's off.
- `main` is gone for now. It will be built again from the prototype, in small
  pieces its owner has read: see `main.md` on the `ideas` branch. Don't create
  it, or push to it, unless asked.
- `ideas` has none of the code, and is never merged.

## Writing

- Update `notes/` with the change it's about. What isn't built yet goes on the
  `ideas` branch.
- `README.md` is for people who use the console. Keep it short.
