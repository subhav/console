What a session is doing
=======================

Status: in use. How the tabs, the sessions button and its list know whether a
session works, waits for the user, or is done.

Its **activity** (`Activity`, in the protocol) is one of these, with a line of text
if there's something to say, how far it is if that's known, and since when:

| State | Shown as | |
| --- | --- | --- |
| `working` | a ring | |
| `blocked` | a dot | It can't go on without the user: on a `question`, a `permission`, or `auth`, a password or a login |
| `done`, `error` | a dot, till it's seen | |
| `idle` | nothing | At a prompt, the shell's or a program's own |

Where it comes from
-------------------

1. **From a program, if one says.** The [Program Status
   Protocol](https://www.superlogical.com/rex/docs/build/program-status), `OSC 7501`,
   is for that. Claude Code is said to use it (not tried here), and any script can:

       printf '\e]7501;state=blocked:kind=question\e\\'

   `internal/vt/report.go` reads one, from a command's terminal or its stderr, on the
   full screen or not; and it's answered if it asks whether we know the protocol. A program can
   report on several things by ID. They're kept by the session
   (`session/reports.go`), and the one shown is the last of those that most need
   the user: blocked, then working, error, done, idle.
2. **Or from how its last command looks** (`command.activity`): it's running, it
   waits for a line after a prompt or with echo off, or it has ended, and with what. One that
   reads keys, or lines in an editor of its own, is idle, as it waits more than it
   works. One that the user stopped with `^C` is idle too, not failed.

When a program ends, what it reported is dropped, but for `done` and `error`, which
stay till the next command. So does a reset of the terminal, `\ec`, drop it all.

What a report says is only shown, as text: it can come from anything a command
prints, a file with `cat` even.

A tab has its own session's from the session, as the `activity` update, but only what's reported: how a
command looks, the page sees by itself, and shows only once it has run a while.

Who's told
----------

The list of a host's sessions is live. A page opens a connection that asks to `watch`
the host, besides those for its tabs; the mux connects to each session, and asks the same
of it (`server/watch.go`). A session answers with its line of the list, again each time that
changes, at most ten times a second; and the mux with the whole list. New sessions
are found by looking in the folder of sockets every 2 seconds, while someone watches.

It costs a connection to each session for each window. A session from an older
console can't be watched, so it's asked every 2 seconds; and an older mux says it doesn't
know how, so then the list is only fetched when it's opened, as it was.

What needs one
--------------

**How a command ended only matters if nobody saw it.** For a tab, that's if it was
behind; for a session in no window, if it was after the last window left it. A session
in another window has its dot there.

Not done
--------

- The older ways to say something: `OSC 9;4`, a percentage, and `OSC 9`, `99` and
  `777`, notifications.
- Notifications of our own.
- Progress isn't shown, though it's known.
- tmux doesn't pass `OSC 7501` on.
