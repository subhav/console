One connection to a host
========================

Status: in use for the app's sessions.

All an app's sessions on a host, whichever tabs and windows they're in, are
over one connection to it: one ssh login, or one `wsl.exe`, or one child here.
So a new tab doesn't wait for a login, and a network that drops is found out,
and got over, once.

ssh can share a connection itself (`ControlMaster`), but Windows' can't.

What it is
----------

The app runs `console server -mux` (`cmd/console/server/mux.go`) where the sessions
are to run, the same way everywhere. That says `{"type":"ready","version":1}`
on a line, past whatever the host's startup files say. From then on its stdin
and stdout are a connection of [yamux](https://github.com/hashicorp/yamux)'s,
which carries streams, each with its own flow control: one that isn't read
holds up only itself. The version is of what's here, not of the session
protocol, which is unchanged, and which this relays without reading.

Over ssh, what it runs is a line of sh that runs the copy of the console there,
or if there's none, says so, with what the host is: `{"type":"absent",…}`
(`runCopy`, `cmd/console/app/ssh.go`). Then the app sends one, compressed, down
the same connection, which puts it in place and runs it. So a first connection
is one login, always, which on a real host is most of the wait: 1.6 s of 1.9.

The copy goes in the user's cache folder. Where that can't be written, is full,
or can't have programs run from it, that line of sh asks once more, for one in the
temporary folder, in `raggedy-console-<uid>`, if that's the user's own. All it
takes there is what BusyBox has. A build that's linked to the C library won't
run where there's another (Alpine), or an older one, and the app says to build
one with `CGO_ENABLED=0`.

The app opens a stream for each session. Its first line says which:

| | |
| --- | --- |
| `{"type":"start","dir":…,"shell":…}` | a new one, in that folder, or else in its `-dir`; with that shell, or else the first it has of `preferredShells`, or else its `-shell`, or the user's |
| `{"type":"attach","session":…}` | one that's running |

and the rest of the stream is as `console server`'s stdin and stdout are. That's
still there, for a client with one session, as VS Code's.

Or it's `{"type":"sessions"}`, answered with the sessions running there, each
asked over its socket, as `console sessions` does; and the shells it has besides
the usual, which a new tab can have. A window keeps one list of
them, for all its tabs, and asks as it's opened; and for the number that are
detached, which the sessions button says, as a shell starts or is left, and as the
window gets the focus. In between it may be out of date: for it not to be, each
session would have to tell every app of its changes.

How long it lasts
-----------------

Until a minute after its last session's tab goes, or the app does. Losing it is
losing every client on it, with no goodbye, so sessions stay, detached; the
pages connect again by themselves, and the first to do so connects for all. Till
its session answers, the host's button says so, with a ring in place of its icon,
and why it can't.

It's lost if ssh exits; or if it doesn't answer, which the app asks every 30
seconds, and gives 30 more. That's long to wait for a tab, after a computer
slept, so opening a session asks too, and gives it 10 seconds before
connecting again.

Ports
-----

What a program on an ssh host serves on its localhost opens here: as an address
is opened (clicked, from its menu, or by a program, through `$BROWSER`), the
page has the app forward its port, if it's one of localhost's (`ports.js`,
`forward.go`). The app listens on localhost here, and each connection is a stream
beside the sessions', which asks to "connect". So there's nothing to log in
for again, or to say as ssh starts, as `ssh -L` would need.

- The port is the same here if it's free, and otherwise any, which the address
  opened then has. A page to sign in on has the program's own address in its
  query (`redirect_uri=`), so that port has to be the same.
- Only what's opened is forwarded: no host is scanned for ports.
- Something has to be listening there, or the user is told that there isn't. The
  mux tries to take the port to see, and doesn't connect: some programs that
  wait for a browser to come back from signing in take only one connection. It
  also keeps a port of this same machine's (ssh to itself) from leading to itself.
- They last until the host has had no session for a minute, so through a lost
  connection; but a connection to one doesn't have ssh log in again.
- While there are any, the bar has a button that lists them (`portsButton`). One
  opens the address last opened on it, as that may have a path, or a key.
- On Linux, only the user's own programs can connect, as to the app itself.
- WSL has localhost be Windows' already.

Each stream has yamux's window, 256 KB, so a download gets 2.4 MB/s over 100 ms
there and back, and 9 over 20. A larger window would have more wait ahead of
a key on a slow link: with six downloads filling 1 MB/s, its echo takes 314 ms
of which 100 are the link's, and with none of them 100.

Measured
--------

Over ssh to the same machine: a first tab in 250 ms, from 430, or with a new
build, 610, from 790; and a new tab in 40, from 250. With a flood
(`seq 1 100000000`) in one tab, a key's echo in another took 3 to 4 ms, over a
link held to 200 KB/s or 1 MB/s, and at worst 112 ms: a flood's session sends no
more than what's to be shown, 85 KB/s.

Next
----

- Who has a session: the app says what it's called as it attaches, for the list.
- `{"type":"kill","session":…}`.
- What sessions have of a login's environment. They, and so their shells, have
  that of the connection they started on. Most of it holds for good (`PATH`),
  but some only as long as a connection does: `SSH_AUTH_SOCK`, with an agent
  forwarded, `SSH_CONNECTION`, `DISPLAY`. A session that's attached to over
  another connection has the old. tmux has the same trouble, and gives the new
  to new shells only, as it can't reach into those running. We can: the mux
  could say the new ones as it attaches, for the shell to set before its next
  command, unless the user has set them since. A program that's running still
  has the old; for the agent, a path that stays the same, and links to the
  latest, would do for that too.
