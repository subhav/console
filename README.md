# Raggedy Console

A shell with a GUI, not a terminal emulator. Bash, zsh, fish, osh or ysh runs
headless behind a WebSocket, and each command becomes a cell: its input, its
output (stdout and stderr apart), its exit status and duration. Output can be
folded, searched, selected and copied like any other text, links in it open,
and paged output (`git log`, `man`) reads on as you scroll. Keys follow the
platform first and terminal habits only where they don't clash; see
[docs/2-design/keyboard.md](docs/2-design/keyboard.md).

Programs that open a web page with `$BROWSER` (`gh auth login`, `az login`,
Python's `webbrowser`, Jupyter) open it in your browser, on your machine,
wherever the shell runs: over ssh, or in WSL.

A program that uses the full screen, like `vim` or `htop`, gets a terminal in
its command's output, as tall as the view, drawn by
[xterm.js](https://xtermjs.org/); it's a first version. Programs that redraw
the screen without switching to the full screen (procps `top`) aren't
supported yet.

## Run

```bash
go run ./cmd/console
```

It opens a window of its own, with tabs (Ctrl-T) and an address bar that says
and changes the folder: Chrome, Edge, Chromium or Brave in app mode, or
without one of those, a tab in the default browser. It exits a few seconds after its last window closes. (On Windows,
see below.) `-dir` sets where shells start, and `-shell` which shell runs:
bash, zsh, fish, osh or ysh (by default, your `$SHELL`, if it's one of those).

Or serve it, for any browser, with no window:

```bash
go run ./cmd/console web
```

Open the URL it prints: it carries a per-launch token. `-addr` sets where it
listens (default `127.0.0.1:14501`). With no display to open a window on, as
over ssh, `console` serves this way too.

Each tab's shell runs in a session of its own, which outlives the
window's connection: a reload, or a connection lost as the computer sleeps
or ssh drops, attaches to it again, commands still running. A session ends
with its shell, a minute after its tab or window closes, or a day after its
connection was lost, if it doesn't come back. `console sessions` lists the
sessions running (with `-ssh host`, on that host); `console sessions -kill
id` ends one.

The app reaches sessions through `console server -mux`, which starts them, or
attaches to them, and relays them over its stdin and stdout. So a session can
run anywhere a command can, and a host needs one connection, however many tabs
are on it. (See
[docs/2-design/windows-and-sessions.md](docs/2-design/windows-and-sessions.md).)

### In VS Code

[vscode/](vscode/README.md) is an extension, with the console in VS Code's
panel and editor tabs.

### On another machine, over ssh

```bash
console -ssh user@host
```

This runs the shell on the host, in a server over ssh, and opens the window
here; `console web -ssh user@host` serves it here instead. Closing the window
ends it all. The console copies itself to the host the first time, into
`~/.cache/raggedy-console/` (or `$XDG_CACHE_HOME`'s, if ssh's commands get it
there), if the host runs the same OS and architecture, so the two are always
the same version; otherwise it runs the `console` on the host's `PATH`, or
`-ssh_console` names one. The host needs only sshd.

The window can't ask for ssh's password, so use a key (with `ssh-agent`, or
one without a passphrase), and connect once from a terminal first to accept
the host's key. The window opens at once and says it's connecting; if it
can't, it says why, and tries again.

### On Windows

On Windows the console's shells run in WSL, and `console.exe`, the console
built for Windows, opens its window onto them: it runs no shells itself, and
opens no console window. Its window is its own, a WebView2 (Edge's engine,
part of Windows 11 and most of Windows 10), with no browser around it, so keys
such as Ctrl+W, Ctrl+N and F5 are all the console's, and the page in it is the
client built into `console.exe`: it matches the window, whatever the version
of the console in WSL. Without WebView2, it opens an Edge or Chrome app window
as other platforms do. `console.exe web` serves it, for any browser. Build it,
and the Linux console beside it, into a folder on the Windows side:

```bash
GOOS=windows go build -ldflags=-H=windowsgui -o console.exe ./cmd/console
GOOS=linux go build -o console-linux-amd64 ./cmd/console
```

For builds to keep and share: `-tags production` turns off Wails' debug
mode (the developer tools, and the browser's menu on a right-click), and
`-trimpath -ldflags="-s -w"` leaves out debug info, a third of the size,
which is what goes to each ssh host. Stack traces stay as they are.

```bash
GOOS=windows go build -tags production -trimpath -ldflags="-s -w -H=windowsgui" -o console.exe ./cmd/console
```

```bash
GOOS=linux go build -trimpath -ldflags="-s -w" -o console-linux-amd64 ./cmd/console
```

Then `console.exe` is all a shortcut needs: it has the console's icon. It
runs `console-linux-amd64` in your default WSL distribution,
where it is, so the two are always the same version; `-wsl=Name` picks
another distribution. Without it, it runs the `console` on WSL's `PATH`.

`console.exe -ssh user@host` runs the shell on another machine instead,
with Windows' own ssh and its agent, and copies `console-linux-amd64` there.
Any console copies a `console-<os>-<arch>` beside it to hosts, rather than
itself; without one, to a host it can't run on, it runs the console installed on the host, which
must be as new as it.

### A window of its own, on Linux and macOS

The window is a browser's there, unless the console is built to have its own,
as `console.exe` does: GTK 4 and WebKitGTK 6.0's on Linux (where they aren't
installed, it's the browser's still), and WebKit's on a Mac, which is untried.

```bash
CGO_ENABLED=0 go build -tags purego ./cmd/console
```

With `production` too, to keep: `-tags purego,production`.

### Without a window of its own

`-tags nowails` leaves out Wails, and all that has to do with it, on any
platform: the window is a browser's. It makes `console.exe` two fifths smaller.

```bash
GOOS=windows go build -tags nowails -ldflags=-H=windowsgui -o console.exe ./cmd/console
```

## Links in output

URLs in output are links, as a program's own (OSC 8) are. So are file
locations, such as `main.go:12:5` from a compiler, `grep -n` or a stack
trace: clicking one opens the file at that line in `$VISUAL` or `$EDITOR`,
if it's an editor with a window of its own that can go to a line (VS Code
and its forks, Sublime Text, Zed, gedit, Kate), or else in VS Code if
`code` is installed. Otherwise the file opens as any file link does, with
the desktop's default application.

Where the shell's machine isn't the one you're at, as over ssh without a
forwarded display, a file link shows the file instead, at its line: beside
the console in the app's window, or in a browser, in a tab of its own.

## Layout

- `cmd/console`: the command: flags, and which of its commands it runs.
  The app and the server share this binary but no code, which a test
  checks.
- `cmd/console/app`: the app. Serves the client, and relays each page's
  WebSocket to a server it runs as a child, here, in WSL or over ssh;
  opens a window onto itself, and exits with it. It alone builds for
  Windows.
- `cmd/console/server`: the server (`console server`): runs each session
  in a process of its own, with a socket to attach to, and relays one over
  its stdin and stdout; and `console sessions`.
- `cmd/console/session`: a session: a shell, run for the client, and what
  the client's requests do to it; its protocol (`protocol.go`, mirrored in
  `web/src/protocol.d.ts`), the output it keeps, rendered into lines, and
  opening file links on the desktop, or reading them to show.
- `internal/shell`: runs a shell on a pty and tells commands,
  their output and their exit apart, plus completion. `server.bash`,
  `server.zsh` and `server.fish` are the shells' halves: bash and zsh read
  requests as lines without line editing; fish serves them in a loop in
  place of its line editor. Oils' osh and ysh need little of one: they take
  commands over a socket.
- `internal/pager`: `$PAGER` (and git's and jj's) for commands run in the
  console, so paged output comes to the client as it's read.
- `internal/browse`: `$BROWSER` for them, which asks the client to open a
  web page.
- `internal/vt`: parses terminal output: text, control characters and
  escape sequences. It's run twice over output: by `internal/shell`, for
  the terminal's own business (where commands start and end, the alternate
  screen, answering queries), and by the session, per command and stream,
  to render it.
- `internal/lines`: renders output into styled lines, as a terminal would
  for programs that write lines, with the last few still able to change.
- `internal/readline`: completion from programs reading lines.
- `web`: the client, with no build step; see [web/README.md](web/README.md).
- `docs/2-design`: design notes.

## Test

```bash
go test ./...
cd web && npm install && npm run check && npm test && npm run e2e
```
