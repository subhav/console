Windows, apps and sessions
==========================

Status: in use. How the console's window reaches its shell, what that
rests on, and what's left.

The pieces
----------

Two, joined by a pipe, with a session's own process beyond the second:

```
 page ──messages──▶ app ──stdio──▶ server ──socket──▶ session: a shell
```

They're one binary, but share no code: the app imports nothing of the
server's, and the server nothing that serves or shows the client
(`cmd/console/isolation_test.go` checks). The protocols' versions are the
one thing they agree on, and the app keeps a copy of them.

- The **server** (`console server -mux`, `cmd/console/server`) runs where
  the shells are: here, on an ssh host, or in WSL. It starts
  **sessions** (`cmd/console/session`), or attaches to them, and relays them all
  over its stdin and stdout ([host-connection.md](host-connection.md)), each a
  JSON message per line. `console server` does so for one session, by itself.
  A session is a shell in a pty, which speaks the session protocol
  (`session/protocol`, `web/src/console/protocol.d.ts`) with the client. It
  knows nothing of HTTP or windows. `hello` says the protocol's version,
  and the session's ID.
- What's of the **host**, not of a session, the session doesn't see
  (`cmd/console/host`). Any connection to one starts
  with what the host is (`host`: its home folder, and whether files open where the
  user sees them, and in what editor); after that it's only copied. To open or read
  a file, the page asks the app (`/file`), and that the host, on a stream of the mux's
  of its own (`cmd/console/app/files.go`), as for ports. So a big one doesn't hold
  up what else is said. VS Code has no mux, and opens files itself.
- The **app** (`console`, `console web`, `console.exe`,
  `cmd/console/app`) serves the web client, and relays each connection a
  page opens to a session. The page says first where that is, or is to start
  (`Place`, in `web/src/app/app-protocol.d.ts`). A window of the app's own is in the app's
  process, and so is all this: its requests and connections go through Wails, and
  there's no port. A browser's is on a loopback port, behind a
  per-launch token (and on Linux, only to the same user: others can read
  the token off the browser's command line, with `ps`), and its connections are
  WebSockets. Past that they're the same: one handler for requests
  (`server.handler`), and one for connections (`server.serve`), which takes
  anything with messages to `Receive` and `Send` (`page.go`). What the app and its pages
  tell each other is in `app-protocol.d.ts`, with a struct for each in Go. What a page is launched
  with, one `Launch`, is a query after its address's `#`, so it can be read, and added to, by hand. Both sides' tests
  have the same examples of it, in `web/test/shared`, as they have of settings. The app reaches
  sessions through a server it
  runs as a child, one for each host: `console server -mux`, `ssh host console server -mux`, or
  `wsl.exe ... console server -mux`. It checks that the session speaks the
  client's version, and starts the first session before any page loads,
  so the shell is there sooner. On an ssh host it finds the console,
  or copies itself there.
  In WSL it's a copy too, `~/.cache/raggedy-console/console-wsl`, made again
  after each install: Windows' disk is slow to read from there, and each
  session has a link to the console in its own folder, for its pager, or on
  another disk, a copy. With two of those for every tab, tabs took up to a
  second to open; now it's 50 ms or less.

On top of the app, a **window**, unless it's `console web`: a browser's
app window (`--app`), whose page comes from the app; or one of the app's own,
through Wails (WebView2's on Windows; WebKit's on Linux and macOS, if built
for that), whose page is the client built into the console. `web/src/app/window.js` has what differs between a page in
a tab, in an app window and in the app's own. An app's window has tabs, each
with a session of its own: [window.md](window.md).

A client in something else has no app: it runs `console server` itself, and
passes the messages on. [The VS Code extension](vscode.md) is one. In the
page, `web/src/console/client.js` joins what any console needs, its session, view and
connection. It, and what it uses, know nothing of the app.

### In web's folders

Each of `web/src` is a layer, and imports only from those before it
(`test/layers.test.js`):

- `ui/`: buttons, menus, lists and dialogs, as any app's would be.
- `console/`: a console, and what one is made of or shows: its session, output, editor
  and finder, and files and variables. With `ui/`, it's all that the VS Code extension has.
- `agent/`: a conversation with a coding agent, as a protocol and as it's drawn ([agent.md](agent.md)).
- `app/`: the app's page: `main.js`, `app.js`, `launch.js`, `connection.js`, `window.js`, the
  settings, and the tabs, bars and menus that `page.js` puts together, for a browser's tab
  (`browser-tab.js`) or the app's window (`app-window.js`).
- `phone/`: the phone's page, which has another shape, around the same consoles ([phone.md](phone.md)).

How a window reaches its shell
------------------------------

| Command | Window | Page from | Server through |
|---|---|---|---|
| `console web` | any browser | the app | a child, here |
| `console` | browser `--app`, or WebKit's (in-process) | the app | a child, here |
| `console -ssh host` | the same | the app | `ssh host console server -mux` |
| `console.exe` | WebView2 | `console.exe` (in-process) | `console.com`, a child there |
| `console.exe -wsl` | the same | the same | `wsl.exe ... console server -mux` |
| `console.exe -ssh host` | WebView2 | `console.exe` | `ssh host console server -mux` |

Ctrl-N opens another window of the same app: a new shell on this machine, in
the folder the first is in, if that's here too, or the nearest
above it if it's gone. The page asks the app (`POST /new`, or `new:` by message
from a WebView2). In a browser's tab the browser keeps the key.

There's more to go to (`web/src/app/places.js`): the host's other sessions, from a
button in the title bar, asked for on its connection (`GET /sessions`); and
other hosts, those in `~/.ssh/config` or one typed (`GET /hosts`), from the
host's button in the address. A browser's tab has one button for both, in its
status bar, which opens the palette. A host opens a
window, and a session a tab; unless a tab, or a window of the app's own, shows
it already (`GET /shown`): then that comes to the front (`POST /raise`; no page
can raise another's window in a browser). An app's window is on one host:
[window.md](window.md#one-host-for-a-window). The app has a relay for each host its pages name (`?host=`,
`hosts.go`). A window asks for the sessions at other times too, so the button can say
how many have no window. ssh still can't ask for a password or about a host
key: only a host it can reach without works.

On Windows, the app's windows, a browser's or a WebView2, take the accent
color the user chose, which the app reads (`accent_windows.go`) and tells the
page: Chromium gives a page the real one (`AccentColor`) only in an installed
web app. Everywhere else, `console web` and WSL included, it's the console's
own blue. A WebView2's
follows it as it changes; a browser's has it as of when it opened.

`web` takes `-ssh` too. Every page connects to the app's port, and each
connection is a session of its own. A browser's app window says goodbye
as it goes (`POST /bye`), so the app can tell a closed window from a
reload or a lost connection; it exits once none is open. A WebView2
window keeps its place as it closes, and the app exits with the last. With no
display, as over ssh, `console` serves instead.

One app for every window
------------------------

With windows of the app's own, one process has them all. A second launch has
the one running open its window, in front, beside the last used, and exits
(`cmd/console/app/single.go`). So a session's window can always be brought to
the front. It's Wails' doing (`SingleInstance`: a mutex and a message on
Windows, D-Bus on Linux); what's sent is where the window is to start, which is
all that `-ssh`, `-dir`, `-attach` and `-shortcut` say.

`-shortcut NAME` is one of the user's shortcuts, looked up in the settings by the launch it's
given to (`shortcuts.go`). Windows keeps a list of them for the taskbar's menu, which the app
gives it as they change.

It's the first launch's process, so on Linux its shells here have that one's
environment, as GNOME Terminal's do.

A launch has a process of its own if

- another flag is given, as those hold for a whole app; `-alone` is for that by
  itself;
- it's another build, or another copy: a new `console.exe` isn't opened by an
  old one that's running;
- the one running doesn't answer in 5 seconds, or is on its way out. Wails
  would leave the user with no window: it waits for a stuck app for good, and
  exits if it can't reach one;
- on Linux, there's no session bus, without which Wails wouldn't start.

A browser's windows are as before: each launch has its own.

Sessions
--------

A session outlives its connection. The server starts it in a
process of its own (in a session of its own, with no terminal, so it
outlives an ssh connection too), which listens on a socket,
`<id>.sock`, beside its log, in `$XDG_RUNTIME_DIR/raggedy-console`, or
`raggedy-console-<uid>` in the temporary folder: a machine's own disk, not
a home folder other machines share.

Any number of clients can be attached to it, and all are sent the same: output,
commands and state. Any may use the shell, with nothing to ask for first. The
last that did is the active one (`terminal`): the terminal has its size and
colors, which the session keeps for each client, so that a command starts with
those of the window it was run in. Only the active client answers a program that
asks something of the terminal, opens the pages programs open, and is given
back lines left unread. If two run a command at once, the second isn't run, and
its client is sent the session as it is.

What a program draws on the full screen is drawn in each window at the active
one's size, so it may be cut off in a smaller one, until that's used.

Sending to a client is part of the session's work: one that takes nothing for
10 s, with what's between full, is dropped, or it would have the running command
wait too. It's sent all it missed when it attaches again.

The page keeps the session's ID (`hello`), or its tabs', for the window, in
`sessionStorage`: a reload, or a connection lost and found again,
attaches to it, and the session
sends it all it needs to show the session as it is: `hello` (`attached`),
the commands it remembers (`command`), each with its cells' last lines, and
its state; and which cleared the terminal (`clear`), so the view starts where it
did. (Ctrl-L is the page's own, and isn't kept.) A program on the full screen draws it again, made to by a
change of size. A session that's gone says so (`gone`); after a reload, the
window starts another.

A window can be left whole ("Detach window"), and its sessions attached to
again, each in a tab ("Attach all detached sessions"), the oldest first, which
is mostly the order the tabs were in. Those open somewhere, or about to end,
aren't among them. Closing a window ends its sessions, unless the user has
it keep them (`keepSessions`); closing a tab always ends its own. `-attach all` opens a window so, with `-ssh` on that host, and with
a new shell if there's none to attach to; `-attach id` opens one on that
session. The page does the attaching (`Page.attachAll`): its place names the
session `all` till it knows which there are.

With no client left, a session stays until it's ended, if the last detached
(`detach`, in the menus and the palette) or was lost (the computer slept, or ssh
dropped). It ends after a minute if the last went on purpose (the page closed or
reloaded, or the app closed: the app says `bye`; or a tab
closed: the page says `leave`, and the app closes their connection once it has heard,
since what a page sends as it closes one itself may be lost), and is listed as closing till then. A browser's WebSocket
says which it was, as one can be lost though it's on one machine: Chromium closes
them all as the computer sleeps. In-process there's nothing to lose. ^C in the app's terminal, or closing it, is
going on purpose too: ssh, which has the same terminal, is started ignoring them
(`uninterrupted`), so that the goodbye gets there. It ends at once with its shell.
A private one, as VS Code's ([vscode.md](vscode.md#sessions)), never stays: it ends
a minute after its last client goes, however that was, and no app lists it. That's
till it's detached from, or its client says to keep it.
`console sessions` lists them, there (with `-ssh`, on that host), and
`-kill id` ends one.

`console log SESSION` lists what was run in one, on the same machine, and
`console log SESSION/COMMAND` prints one with its output, as text
(`cmd/console/server/log.go`). It's for a program that isn't the session's own,
above all a coding agent: the user copies a reference (`Session.reference`) and
pastes it in a question, and the agent reads as much as it needs. That needs
nothing of the agent but that it can run a command. hello says how to run it
(`log`), as over ssh the console is a copy that isn't on `$PATH`. It reads only,
but it's no boundary: whoever is the same user can open the socket, and type to the shell.
It finds nothing for an agent with another `$XDG_RUNTIME_DIR`, or shut in a
sandbox. What a program drew on the full screen isn't kept, so it isn't there.

Copying the console: over ssh, the app runs a copy of itself, or of the
`console-<os>-<arch>` beside it, so it's always the same version. Where the copy
goes, and how it gets there, is in [host-connection.md](host-connection.md).

Constraints found on the way
----------------------------

How sure each is: seen means it happened in a test or on Windows; read
means it's from the code or the documentation, untried.

- WebView2 serves a page in-process (Wails' `wails.localhost`) only by
  answering requests. A WebSocket to it fails at once, and the app's handler
  never sees it (seen in Edge 159's, with `tools/webview2-test`, in 45b4841).
  So a window's connections are Wails' streams, which have a WebSocket's
  interface but are made of requests: what the app says is the answer to one
  that's held till there's some, for all the window's streams, and what the page
  says is a request each.
- WebView2 ignores a page's `window.close()` unless the app handles it,
  and Wails doesn't. (Seen: an older page's close left the window open
  until its server exited.) The window's page asks the app instead,
  by message.
- Wails' Linux and macOS code, with cgo, links GTK or AppKit. The app, the
  server and the pager are one binary, which must start on a host with neither
  (and be built without a C compiler), so it's used only with its `purego` build
  tag, which finds them as it runs. Such a build runs as a server with no
  display, and with GTK and WebKitGTK missing (seen, on Linux); but it needs
  glibc, and is slower to start by 30 ms, so ssh takes a
  `console-<os>-<arch>` beside it instead, if there's one.
- From WSL, Ctrl-C doesn't end `console.exe web`, built with
  `-H=windowsgui`. WSL ends a Windows program when its Linux side goes, unless
  it's a windowed one, by the subsystem in its header; that it leaves running.
  Read, in WSL's `interop.cpp`. One built without the flag is ended.
- Windows won't have a running program overwritten or deleted, but it may be
  renamed: so `install.sh` puts a new `console.exe` in place of one that's
  open. New tabs and windows of the old one run the new one's sessions.
- Defender's machine-learning model flags the unsigned `console.exe`
  (Trojan:Win32/Bearfoos.A!ml). Code signing is the fix; reporting false
  positives works per build.

Later, maybe
------------

- A binary of the server's own, if loading the app's code in each server
  comes to matter (about 4 MB more memory per server, measured, and a
  millisecond more to start): the packages are already apart.
- ssh's password and host key prompts, in the window: it already opens
  before the session starts, says it's connecting, and why it can't.
- A single-file `console.exe` with the Linux build embedded: needs the
  Linux build first, so a build program, not `go generate` (which `go
  build` never runs, and a binary that can't be committed would leave a
  fresh checkout unbuildable).
- Version information and a manifest in `console.exe`'s resources; code
  signing.

What's left
-----------

- **Logging.** Only `console.exe` without a terminal logs to a file
  (`app.log`); sessions' lines go through it unchanged.
- **Untested pieces.** The WebView2 window runs only on Windows, by hand.
- **macOS** is tested only on GitHub's Macs. What its terminals do differently:
  - Only `TIOCEXT` turns `EXTPROC` on; setting modes leaves it as it was.
  - Setting modes or signaling (`TIOCSIG`) through a pty's master discards
    output not yet read, so modes are set by the terminal and ^C is a
    signal to the foreground process group.
  - `/bin/bash` is 3.2, and the console needs 4.2. The default shell, zsh,
    is new enough.
  - Programs reading lines with readline aren't recognized, as that takes
    `/proc`: they get keys as typed, without the prompt's completion.
- **An older console on a host**, if it's one installed there (`-ssh_console`,
  or in WSL). One that hasn't `console server -mux` says so, and the app says
  what to do.
