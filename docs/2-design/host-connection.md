One connection to a host
========================

Status: proposed, not built. What the app and a host would say to each other
over one lasting connection, in place of one for each tab.

Why
---

Each tab is an ssh login of its own, and so is each look at the list of
sessions. So a new tab waits for a login, the list is as old as the last look,
and a network that drops is found out, and got over, by each tab apart. Now
that a window is on one host, and one app has all the windows, there's one
place to keep one connection.

ssh can share a connection itself (`ControlMaster`), but Windows' can't.

What stays as it is
-------------------

- The session protocol (`session/protocol.go`, version 3), between a client
  and its session. The host's connection carries its messages without reading
  them.
- A page has a WebSocket for each tab, and knows of no other connection.
- A session is a process of its own, with a socket, and outlives connections.
- `console server`, for one session on stdin and stdout: what VS Code runs, and
  what this is made of.

The connection
--------------

The app runs `console host` where sessions run: over ssh, in WSL, or here, the
same way everywhere. It lasts as long as a window is on that host. Each line, both ways,
is a channel's number, a space, and a message:

    0 {"type":"hello","version":1,"host":"devbox","home":"/home/me"}
    1 {"type":"hello","version":3,"session":"a1b2c3",…}
    1 {"type":"run","command":"ls"}

Channel 0 is about the host. Any other is a session's, as `console server` has
it now. The number is outside the message so that neither end reads a message to pass it on.

On channel 0, the app says:

| | |
| --- | --- |
| `hello` `{as}` | first: what to call this app to others, the machine's name |
| `open` `{channel, session?, dir?, shell?}` | attach to a session, or start one, on a channel of the app's choosing |
| `close` `{channel}` | the client went on purpose (`bye`, now) |
| `took` `{channel, bytes}` | what a page has taken: see Pace |
| `end` `{session}` | end a session, attached or not |

and the host:

| | |
| --- | --- |
| `hello` `{version, host, home}` | first |
| `sessions` `{sessions}` | all of them, at first and whenever one changes |
| `closed` `{channel, message?}` | the channel is done, and why, if it couldn't open |

A session in the list is what `console sessions -json` says of one, and `by`:
which app has it, by the name in its `hello`, and nothing if it's detached. The
whole list is sent each time, at most a few times a second: it's short, and
there's then no telling what was missed.

Losing it is losing every channel, with no `close`: sessions wait for a day, as
they do now. The app connects again once, for all of them, and opens each
session again.

Taking over
-----------

`open` of a session another app has takes it, as now: the app says so first, as
it knows `by`. The one it's taken from hears `gone`, which would say by whom.

Pace
----

Now, each session has a pipe. If a page is slow, its pipe fills, the session
waits, and sends the latest when it can, not all there was. One pipe for all
would lose that: a slow tab would hold up the rest, or the app would keep all
that it hasn't taken.

So each channel has an allowance, 256 KB, say. The host stops reading a
session's socket once that much is on its way, till `took` says it has arrived.
Nothing changes for the session, which waits as it does for a full pipe. The
host sends the channels that have something by turns, so a flood in one tab is
at most a turn's wait for a key's echo in another.

What could go wrong
-------------------

- One slow network carries every tab, so a lost packet holds up all of them. Over ssh to
  one host they mostly share that fate already.
- A bug in `console host` takes down every tab's connection there, though no
  session.
- An older console on a host has no `host` command. It says `unknown command`,
  and the app says to update it, as now.

To decide
---------

- **Take over, or share?** Two clients of one session is multiplayer, for
  later. `open` could then take `{share: true}`; nothing here is in its way.
- **How the host knows what changed.** Each session is a process. Either the
  host keeps a connection to each session's socket, which tells it of changes
  (a new first message, `watch`), and watches the folder for new sockets; or
  it asks each every second or so. The first is right, and more to build.
- **VS Code**: a `console server` for each terminal, as now, or `console host`.
  It can stay until it matters.

In what order
-------------

1. `console host` with channels and the pace, and the app's relay on it. New
   tabs are then fast, and the rest is as it was.
2. `sessions` as they change, and `by`: the address's list is then live, and
   says who has a session.
3. The state of the connection on the host's button: connecting, lost, back.
