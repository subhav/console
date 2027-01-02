<picture>
  <source media="(prefers-color-scheme: dark)" srcset="web/static/balloon-dark.svg">
  <img src="web/static/balloon.svg" alt="" height="160">
</picture>

# Raggedy Console

A terminal that works like a notebook. Each command keeps its own output, exit
status and time, and you can fold, search, select and copy it like any other
text. It runs your own shell, with your own setup, here or over ssh.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="notes/images/console-dark.png">
  <img src="notes/images/console-light.png" alt="A console on a remote host. A build's output is folded. A test has failed, with its error marked as stderr, and the file it names is open beside it, at the line.">
</picture>

- Runs bash, zsh, fish, osh, ysh and PowerShell, or a plain sh where there's nothing else.
- Keeps stdout and stderr apart.
- Opens links in output, including file locations such as `main.go:12`.
- Shows paged output (`git log`, `man`) in place, loading more as you scroll.
- Opens web pages in your own browser when a program asks for one
  (`gh auth login`, Jupyter), even over ssh or from WSL.
- Uses your platform's keyboard shortcuts first, and a terminal's where they
  don't clash. See [keyboard.md](notes/keyboard.md).

Full-screen programs such as `vim` and `top` run too, in place of their output.
This is still basic.

## Quick start

You need Go. From this folder:

```bash
go run ./cmd/console
```

This opens a window with tabs and an address bar for the current folder. To use
a browser tab instead, run this and open the URL it prints:

```bash
go run ./cmd/console web
```

On Windows, [build it](#for-windows) first.

## Build

```bash
CGO_ENABLED=0 go build ./cmd/console
```

This console's window is Chrome, Edge, Chromium or Brave in app mode, or a tab
in your default browser if you have none of them.

### Install it

On Linux, this builds the console with a native window (below) into
`~/.local/bin` and adds it to your desktop's apps. In WSL or Git Bash, it builds the
Windows app into `%LocalAppData%\raggedy-console`. Run it again to update.

```bash
./install.sh
```

### With a native window

On Linux this uses GTK 4 and WebKitGTK 6.0, and a browser if they aren't
installed. It runs on macOS too, but has only been tested on GitHub's Macs,
not by hand.

```bash
CGO_ENABLED=0 go build -tags purego ./cmd/console
```

### For Windows

Shells run in WSL, or on Windows itself: PowerShell, Git's bash, or bash, zsh or fish on MSYS2
or Cygwin. `install.sh` does all of this. By hand, build the app, and the consoles that it runs in
each, into the same Windows folder:

```bash
GOOS=windows go build -ldflags=-H=windowsgui -o console.exe ./cmd/console
```

```bash
CGO_ENABLED=0 GOOS=linux go build -o console-linux-amd64 ./cmd/console
```

```bash
GOOS=windows go build -tags nowails -o console.com ./cmd/console
```

The last needs Microsoft's console beside it, `conpty.dll` and `OpenConsole.exe`. This downloads
them, into `internal/conpty/amd64` and `arm64`:

```bash
go generate ./internal/conpty
```

Then open `console.exe`. Its window is native, using WebView2.

### For other hosts

Over ssh, the console copies itself to the host. If the host has a different OS
or architecture, build a console for it and put it beside yours, named
`console-<os>-<arch>`:

```bash
GOOS=linux GOARCH=arm64 go build -o console-linux-arm64 ./cmd/console
```

### Build options

- `-trimpath -ldflags="-s -w"` leaves out debug info.
- `-tags production` turns off the native window's developer tools.
- `-tags nowails` leaves out native windows.

## Use

| Flag | |
| --- | --- |
| `-dir` | Folder to start in. Default: your home folder |
| `-shell` | Shell to run. Default: `$SHELL` if it's supported, otherwise bash (on a Mac, zsh), or `sh` if there's none. To open one tab with another, right-click the new tab button |
| `-ssh` | [Host to run shells on](#over-ssh) |
| `-attach` | A session to open, by its ID, or `all` for every detached one, each in a tab |
| `-wsl=NAME` | On Windows, the WSL distribution to use, if not the default. `-wsl=false` for Windows itself |
| `-addr` | Address to listen on. Default for `web`: `127.0.0.1:14501` |
| `-phone` | [The https address phones may use](#from-a-phone). Without it, none can |
| `-phone_addr` | Address to listen on for them. Default: `127.0.0.1:14502` |

### Sessions

Each tab has its own session, which keeps running if you reload the page or
lose the connection. The tab reattaches by itself. A session ends:

- when its shell exits;
- a minute after you close its tab or window.

It keeps running if you detach it from the menu, or if its connection is lost.
**Detach window** does that for every tab, and `console -attach all` brings them
back (with `-ssh HOST`, those on another machine).
You can open one session in several windows, and use it from any of them.

`console sessions` lists the running sessions, and `console sessions -kill ID`
ends one. Add `-ssh HOST` for those on another machine.

### With a coding agent

**New agent tab**, in the menu, opens a conversation with Claude in the shell's
folder, or goes on with one you've had there. It needs Claude's adapter on that
machine, signed in as you are to Claude Code:

```bash
npm install -g @agentclientprotocol/claude-agent-acp
```

`-agent` runs another that speaks the
[Agent Client Protocol](https://agentclientprotocol.com). Files, pictures
and long texts can be pasted or dropped into a question. Detached, as a shell can be, it
works on, and is listed with the other sessions.

To ask about something you ran, point at the command, press **Copy for an agent**,
and paste that in your question. It's a reference, with which any agent on that
machine can read the command and its output: one in a tab, or Claude Code in a
terminal. **Copy session for an agent**, in the command palette, does the same for
all you ran.

### Over ssh

```bash
console -ssh user@host
```

The shell runs on the host and the window opens here. The host needs only sshd
and a shell, such as BusyBox's. The console copies itself there the first time,
into `~/.cache/raggedy-console`, or the temporary folder if it can't.
If there's [no build for the host](#for-other-hosts), it uses the `console` on
the host's `PATH`, or the one `-ssh_console` names, which must be as new as
yours.

Connect with plain `ssh` once first, to accept the host's key. Use an ssh key
that doesn't need a password typed, as the window can't ask for one.

### File links

Clicking a file in output opens it in its default app, or if it has a line
number, in your editor at that line. The editor is `$VISUAL` or `$EDITOR`, if
that's VS Code or a fork, Sublime Text, Zed, gedit, GNOME Text Editor or Kate;
otherwise it's VS Code, if it's installed. The console asks before opening a
program, as that could run it. In WSL, scripts open in your editor too.

Over ssh, the file is shown in a panel beside the console, or in a new browser
tab.

Right-click a link to choose where it opens, or to copy it. A file on an ssh host
can open in VS Code on your computer, with its Remote - SSH extension.

### Web pages on another host

Over ssh, a link to a page on the host's `localhost`, such as a development
server's, opens in your browser: the console forwards its port. So does a page
a program opens, and one to sign in on that goes back to the program after.
While there are any, a button by the address lists them, to open again or stop.

### Settings

They're in the window's menu, or by Ctrl-, (Cmd-, on a Mac). They're kept in
`settings.json`: in `~/.config/raggedy-console` on Linux,
`~/Library/Application Support/raggedy-console` on a Mac, and
`%AppData%\raggedy-console` on Windows. Each is optional:

```json
{
  "font": "JetBrains Mono",
  "fontSize": 14,
  "appearance": "dark",
  "shell": "fish",
  "status": ["git", "venv"],
  "statusIn": "prompt"
}
```

`shell` is for new sessions on every host that has it; with several, as in
`["fish", "bash"]`, it's the first that the host has. `host` is where windows open: a
host from your `~/.ssh/config`, or on Windows, a WSL distribution. `status` is what's shown of the shell's status: `git`, `jj`, `venv`, `conda`, `nix` and
`container`, or fewer. `statusIn` is where: `bar`, the address bar, or `prompt`. Windows that are open follow when you go back to them.

Two are only in the file: `keepOutput`, how many megabytes of output a session keeps
(64), and `keepClosed`, for how many minutes a closed tab can be opened again (1).

### From a phone

An experiment, off until you turn on **Phones** in Settings, under Experiments. A
phone you pair can use your sessions: see which wait for you, answer them, agents
too, and run commands. It needs a private https address that leads to this computer,
such as [Tailscale Serve](https://tailscale.com/kb/1312/serve)'s:

```bash
tailscale serve --bg 14502
```

Give that address in Settings, as `https://devbox.example.ts.net`. Then choose **Phones** in the palette, and scan the code. Whoever has a paired
phone can run commands as you: if you lose it, remove it there. Don't put the
address on the open internet. See [phone.md](notes/phone.md).

### In VS Code

There's an extension that puts the console in VS Code's panel and editor tabs.
See [vscode/README.md](vscode/README.md).

## Code

The app and the server are one binary. The app shows the window and runs
`console server` wherever the shells are: here, in WSL or over ssh.

| | |
| --- | --- |
| `cmd/console` | Flags and subcommands |
| `cmd/console/app` | The app: windows, serving the client, connecting to hosts |
| `cmd/console/host` | What a client is told of the host, and opening and reading its files |
| `cmd/console/server` | The server: starts sessions and attaches to them |
| `cmd/console/session` | A session: its shell and its output |
| `cmd/console/session/protocol` | What a session and its clients say to each other |
| `internal/shell` | Runs a shell and tells its commands and their output apart |
| `internal/terminal` | What a shell needs of its terminal |
| `internal/pty` | That terminal, on Linux and macOS |
| `internal/conpty` | On Windows, and Microsoft's console for it |
| `internal/conhost` | There too, in a console that's our own, to try |
| `internal/wincon` | What those two have in common |
| `internal/posix` | The Unix that Git's bash is on, there |
| `internal/process` | What the system knows of a process |
| `internal/vt` | Parses terminal escape sequences |
| `internal/lines` | Renders output into styled lines |
| `internal/conformance` | Runs other terminals' tests on those two |
| `internal/manual` | What the man pages say of a command's options |
| `internal/pager` | The `$PAGER` that commands get |
| `internal/browse` | The `$BROWSER` that commands get |
| `internal/readline` | Completion inside programs such as `python` |
| `internal/termios` | Gets and sets a terminal's modes |
| `web` | The client, with no build step. See [web/README.md](web/README.md) |
| `vscode` | The VS Code extension |

How it's designed, and why, is in [notes](notes), which Claude writes as it works.

## Test

```bash
go test ./...
```

```bash
cd web && npm install && npm run check && npm test && npm run e2e
```

The end-to-end tests are skipped without Playwright. See [web/README.md](web/README.md#develop).
