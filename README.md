# Raggedy Console

A shell with a GUI, not a terminal emulator. Bash or fish runs headless
behind a WebSocket, and each command becomes a cell: its input, its output
(stdout and stderr apart), its exit status and duration. Output can be
folded, searched, selected and copied like any other text, links in it open,
and paged output (`git log`, `man`) reads on as you scroll. Keys follow the
platform first and terminal habits only where they don't clash; see
[docs/2-design/keyboard.md](docs/2-design/keyboard.md).

Programs that need a terminal (full-screen ones like `vim` and `top`) aren't
supported yet.

## Run

```bash
go run ./cmd/console
```

Open the URL it prints: it carries a per-launch token. `-addr` sets where it
listens (default `127.0.0.1:14501`), `-dir` where shells start, and `-shell`
which shell runs: bash, or fish (the default if it's your `$SHELL`).

Or run it as an app, in a window of its own:

```bash
go run ./cmd/console -app
```

It opens Chrome, Edge, Chromium or Brave in app mode (no tabs or address
bar), and exits a few seconds after its last window closes. On WSL it opens
Windows' Edge or Chrome. Without one of those it opens a tab in the default
browser. It remembers where its window was.

A window that loses its connection without closing, as when the computer
sleeps, reconnects when it can, to a new shell: the old one, and whatever it
was running, is gone. The server waits up to 12 hours for it.

`-app` is a launcher: it runs the server as `console -serve`, which says how
to reach it on stdout and exits when no window is open or its stdin closes,
and it opens the window here. So the server can run anywhere a command can.

### On another machine, over ssh

```bash
console -app -ssh user@host
```

This runs the server on the host, tunnels to it over ssh (to a Unix socket
there that only you can use), and opens the window here. Closing the window
ends it all. The console copies itself to the host the first time, into
`~/.cache/raggedy-console/`, if the host runs the same OS and architecture, so
the two are always the same version; otherwise it runs the `console` on the
host's `PATH`, or `-ssh_console` names one. The host needs only sshd.

The window can't ask for ssh's password, so use a key (with `ssh-agent`, or
one without a passphrase), and connect once from a terminal first to accept
the host's key. If it fails to start, the window says why.

### From a Windows shortcut

When it runs in WSL, build it somewhere fixed (`go build -o
~/.local/bin/console ./cmd/console`), copy `web/static/console.ico` to the
Windows side for the shortcut's icon, and give the shortcut a target that
opens no console window, such as:

```
"C:\Program Files\WSL\wslg.exe" --cd ~ -- ~/.local/bin/console -app
conhost.exe --headless wsl.exe --cd ~ -- ~/.local/bin/console -app
```

Add `-ssh user@host` for another machine, through WSL's ssh and its keys.

Or, without WSL, build the launcher for Windows, which runs no shells itself
and opens no console window, and give the shortcut it as the target, with
`-app -ssh user@host`:

```bash
GOOS=windows go build -ldflags=-H=windowsgui -o console.exe ./cmd/console
```

It uses Windows' own ssh and its agent. It can't copy itself to a Linux host,
but it copies a Linux build beside it, as `-ssh` copies the console itself
elsewhere, so build that too:

```bash
GOOS=linux GOARCH=amd64 go build -o console-linux-amd64 ./cmd/console
```

(Any launcher copies a `console-<os>-<arch>` beside it to hosts it can't run
on.) Without one, it runs the console installed on the host, which must be
as new as the launcher.

## Links in output

URLs in output are links, as a program's own (OSC 8) are. So are file
locations, such as `main.go:12:5` from a compiler, `grep -n` or a stack
trace: clicking one opens the file at that line in `$VISUAL` or `$EDITOR`,
if it's an editor with a window of its own that can go to a line (VS Code
and its forks, Sublime Text, Zed, gedit, Kate), or else in VS Code if
`code` is installed. Otherwise the file opens as any file link does, with
the desktop's default application.

## Layout

- `cmd/console`: the command: flags, and which of the two it runs.
- `cmd/console/server`: the server. One shell session per connection, the
  WebSocket protocol (`protocol.go`, mirrored in `web/src/protocol.d.ts`),
  and opening file links on the desktop.
- `cmd/console/launch`: the launcher (`-app`). Runs a server, here or over
  ssh, and opens its window; it alone builds for Windows.
- `internal/shell`: runs bash or fish on a pty and tells commands, their
  output and their exit apart, plus completion. `server.bash` and
  `server.fish` are the shells' halves: bash reads requests as lines
  without line editing; fish serves them in a loop in place of its line
  editor.
- `internal/pager`: `$PAGER` for commands run in the console, so paged output
  comes to the client as it's read.
- `internal/readline`, `internal/vt`: completion from programs reading lines,
  and scanning terminal escape sequences.
- `web`: the client, with no build step; see [web/README.md](web/README.md).
- `docs/2-design`: design notes.

## Test

```bash
go test ./...
cd web && npm install && npm run check && npm test && npm run e2e
```
