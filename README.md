# Raggedy Console

A shell with a GUI, not a terminal emulator. Each command is a cell, with its
input, its output, its exit status and how long it took. You can fold, search,
select and copy output like any other text.

- Runs bash, zsh, fish, osh and ysh.
- Keeps stdout and stderr apart.
- Opens links in output, including file locations such as `main.go:12`.
- Shows paged output (`git log`, `man`) in place, loading more as you scroll.
- Opens web pages in your own browser when a program asks for one
  (`gh auth login`, Jupyter), even over ssh or from WSL.
- Uses your platform's keyboard shortcuts first, and a terminal's where they
  don't clash. See [keyboard.md](docs/2-design/keyboard.md).

Full-screen programs such as `vim` and `htop` run in a terminal inside their
cell. This is still basic, and programs that redraw the screen without
switching to full screen, such as `top`, don't work yet.

## Run

You need Go. From this folder:

```bash
go run ./cmd/console
```

This opens a window with tabs and an address bar for the current folder. The
window is Chrome, Edge, Chromium or Brave in app mode, or a tab in your default
browser if you have none of them. Windows, Linux and macOS can also have
[a native window](#native-window).

To use it in a browser tab instead, run this and open the URL it prints:

```bash
go run ./cmd/console web
```

It also does this when there's no display, as over ssh.

The rest of this page assumes you've built `console` and put it on your `PATH`:

```bash
go build ./cmd/console
```

| Flag | |
| --- | --- |
| `-dir` | Folder to start in. Default: your home folder |
| `-shell` | Shell to run. Default: `$SHELL` if it's supported, otherwise bash |
| `-ssh` | [Host to run shells on](#over-ssh) |
| `-addr` | Address to listen on. Default for `web`: `127.0.0.1:14501` |

### Sessions

Each tab has its own session, which keeps running if you reload the page or
lose the connection. The tab reattaches by itself. A session ends:

- when its shell exits;
- a minute after you close its tab or window;
- a day after its connection was lost, if it hasn't come back.

A session you detach from the menu keeps running until its shell exits.

`console sessions` lists the running sessions, and `console sessions -kill ID`
ends one. Add `-ssh HOST` for those on another machine.

### Over ssh

```bash
console -ssh user@host
```

The shell runs on the host and the window opens here. The host needs only sshd:
the console copies itself there the first time, into `~/.cache/raggedy-console`.

Connect with plain `ssh` once first, to accept the host's key. Use an ssh key
that doesn't need a password typed, as the window can't ask for one.

If the host has a different OS or architecture, build a console for it and put
it beside yours, named `console-<os>-<arch>`:

```bash
GOOS=linux GOARCH=arm64 go build -o console-linux-arm64 ./cmd/console
```

Without one, the host's own `console` is used, from its `PATH` or from where
`-ssh_console` says. It must be as new as yours.

### On Windows

Shells run in WSL. Build the Windows app and the Linux console it runs there
into the same Windows folder:

```bash
GOOS=windows go build -ldflags=-H=windowsgui -o console.exe ./cmd/console
```

```bash
GOOS=linux go build -o console-linux-amd64 ./cmd/console
```

Then open `console.exe`. It uses your default WSL distribution, or the one you
name with `-wsl=NAME`. `console.exe -ssh user@host` uses Windows' own ssh.

### Native window

| | Uses | |
| --- | --- | --- |
| Windows | WebView2 | Built in |
| Linux | GTK 4 and WebKitGTK 6.0 | Build with `-tags purego` |
| macOS | WebKit | Build with `-tags purego`. Not tested yet |

```bash
CGO_ENABLED=0 go build -tags purego ./cmd/console
```

If the libraries aren't installed, the window is a browser's. To leave native
windows out and get a smaller binary, build with `-tags nowails`.

For a build to keep, add the `production` tag, which turns off the developer
tools, and `-trimpath -ldflags="-s -w"`, which leaves out debug info.

### In VS Code

There's an extension that puts the console in VS Code's panel and editor tabs.
See [vscode/README.md](vscode/README.md).

## File links

Clicking a file location in output opens the file at that line. It uses
`$VISUAL` or `$EDITOR` if that's a supported graphical editor (VS Code and its
forks, Sublime Text, Zed, gedit or Kate), then VS Code if it's installed, then
the default app for the file.

Over ssh, the file is shown in a panel beside the console, or in a new browser
tab.

## Code

The app and the server are one binary. The app shows the window and runs
`console server` wherever the shells are: here, in WSL or over ssh.

| | |
| --- | --- |
| `cmd/console` | Flags and subcommands |
| `cmd/console/app` | The app: windows, serving the client, connecting to hosts |
| `cmd/console/server` | The server: starts sessions and attaches to them |
| `cmd/console/session` | A session: its shell, its output and the protocol |
| `internal/shell` | Runs a shell and tells its commands and their output apart |
| `internal/vt` | Parses terminal escape sequences |
| `internal/lines` | Renders output into styled lines |
| `internal/pager` | The `$PAGER` that commands get |
| `internal/browse` | The `$BROWSER` that commands get |
| `internal/readline` | Completion inside programs such as `python` |
| `web` | The client, with no build step. See [web/README.md](web/README.md) |
| `vscode` | The VS Code extension |

Design notes are in [docs/2-design](docs/2-design).

## Test

```bash
go test ./...
```

```bash
cd web && npm install && npm run check && npm test && npm run e2e
```

The end-to-end tests are skipped without Playwright. See [web/README.md](web/README.md#develop).
