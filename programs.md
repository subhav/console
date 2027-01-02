# Two programs, and a design that shows itself

Talked over after the Windows work. For once the branches are together: it touches
`main.go`, the installer and the packages' names. What's said to be agreed is; the rest is
where the talk got to.

## How it is

```
app ── one connection for each host ── the go-between ─┬─ socket ─ session ─ shell
                                                       └─ socket ─ session ─ shell
```

- A **session** is a process of its own, which waits for clients on a socket. The folder
  of sockets is the list of sessions. No one process has them all, as tmux's does.
- The **go-between** (`console server -mux`) starts sessions, finds their sockets, and
  relays. It lasts as long as the app's connection.

It's worth keeping: there's no daemon to look after, a crash costs one tab, and an update ends
nothing. What it costs: sessions of several versions may be running, which the app has to
understand; what spans sessions has to be put together by the go-between; and memory, which
hasn't been measured.

**Agreed:** the design should be plain from the names, and isn't. "Server" is the command, the
Go package and the go-between, and none of them is the one process it sounds like. Whether
the word goes altogether is open.

## The app and the rest, apart

**Agreed:** two programs, in place of one that's both.

On Linux and macOS one file can be both, as a program there has whatever terminal it's
started with. On Windows a file is built either to have a console or to have none, so there
are two already: `console.exe`, and `console.com`, the same program again. `console.com` stays
as it is until this is done.

Names, as tmux has it, where what you type is also the server, and it has no other name:

- `console` is what you type: it runs sessions, lists them, attaches to them, and is
  copied to hosts.
- `raggedy-console` is the app, opened by its icon, or by `console` with nothing after it.

To settle:

- A lone `console` can't copy itself to a host and be the app there too. The app would always
  need the other beside it.
- `console web` is the app's to do. On a host with only `console`, there'd be none.

## The shell package, in parts

**Agreed.** The first cut is between the terminal (a pty; or on Windows, ConPTY and our
program in the console) and the rest. How is in [our own console host](console-host.md#the-shell-package-comes-first),
which needs it, so it may come before the rest of this page.

"Keeper", that program's name, says little. "Console helper" is an offer; "agent", the usual
word, is taken.

## What Windows showed up

The first two have nothing to do with Windows, and could go on `prototype`.

- **Windows looks like a remote host**, as anything but the default host does. Remote should
  be what's over ssh, and WSL's distributions and Windows be known by name.
- **The default host and shell.** A setting, `host`, for where windows open: a distribution,
  `Windows`, or an ssh host. And `shell` may be a list, `["fish", "bash"]`, for the first that
  the host has.
- **Spaces in the address** (`claude/experiments`). A space goes in a folder's conversations
  only if no folder begins with what's typed, so `Program Files` can be typed. With an arrow on a
  folder, Space always does. It hasn't been tried with Windows' paths.
- **`stty` in place of Perl**, to ask MSYS2's runtime for the terminal's modes. It's beside any of
  its shells, where Perl may not be, and has to be that installation's. To be measured: a
  process each time.
- **MSYS2's shells, then Cygwin's.** Cygwin's `pwd` has no `-W`, so folders take `cygpath -m`.
- **`install.sh` from Git Bash** installs as if on Linux. It should do as it does in WSL.
