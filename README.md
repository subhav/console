# Raggedy Console

A shell with a GUI, not a terminal emulator. Bash runs headless behind a
WebSocket, and each command becomes a cell: its input, its output (stdout
and stderr apart), its exit status and duration. Output can be folded,
searched, selected and copied like any other text, links in it open, and
paged output (`git log`, `man`) reads on as you scroll. Keys follow the
platform first and terminal habits only where they don't clash; see
[docs/2-design/keyboard.md](docs/2-design/keyboard.md).

Programs that need a terminal (full-screen ones like `vim` and `top`) aren't
supported yet.

## Run

```bash
go run ./cmd/console
```

Open the URL it prints: it carries a per-launch token. `-addr` sets where it
listens (default `127.0.0.1:14501`) and `-dir` where shells start.

Or run it as an app, in a window of its own:

```bash
go run ./cmd/console -app
```

It opens Chrome, Edge, Chromium or Brave in app mode (no tabs or address
bar), and exits a few seconds after its last window closes. On WSL it opens
Windows' Edge or Chrome. Without one of those it opens a tab in the default
browser. It remembers where its window was.

To start it from a Windows shortcut when it runs in WSL, build it somewhere
fixed (`go build -o ~/.local/bin/console ./cmd/console`), copy
`web/static/console.ico` to the Windows side for the shortcut's icon, and give
the shortcut a target that opens no console window, such as:

```
"C:\Program Files\WSL\wslg.exe" --cd ~ -- ~/.local/bin/console -app
conhost.exe --headless wsl.exe --cd ~ -- ~/.local/bin/console -app
```

## Layout

- `cmd/console`: the server. One bash session per connection, the WebSocket
  protocol (`protocol.go`, mirrored in `web/src/protocol.d.ts`), and opening
  file links on the desktop.
- `internal/bash`: runs bash on a pty and tells commands, their output and
  their exit apart (`server.bash` is its rcfile), plus completion.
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
