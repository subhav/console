# Glossary

What words mean here, where that's something in particular. Use these in code,
comments and notes, one word for one thing; and change this page with them.

```
page ──messages──▶ app ──stdio──▶ mux ──socket──▶ session ──pty──▶ shell
└──── here, where the user is ───┘ └──────── on the host ───────────────┘
```

## What runs

- **Shell**: bash, zsh, fish, osh, ysh, PowerShell or a plain sh, which runs the commands.
  How each is made to is its **driver** (`internal/shell`); the part of that in
  the shell's own language is its **command server** (`server.bash`).
- **Terminal**: what the shell and its commands run in (`internal/terminal`), of
  which we have the far end. `internal/pty` is Unix's, `internal/conpty` and
  `internal/conhost` Windows', and they know nothing of shells. What's **in front** there is the job that has the terminal: a command's
  program, or the shell itself.
- **Session**: a shell and what it has run, in a process of its own, which can
  outlive the window. In code it's `session.Session`, which has the commands,
  their output and the clients, around a `shell.Shell`: the shell's process and
  its terminal. The app's `session` is its end of one.
- **Server**: `console server`, which starts sessions or attaches to them, for
  one client. In the client and the protocol, "the server" is whatever is at the
  other end: the session, mostly.
- **Mux**: `console server -mux`, the same for all the app's sessions on a host,
  over one connection.
- **Console host**: what serves a console of Windows' to the programs in it: conhost.exe,
  OpenConsole.exe for ConPTY, or us (`internal/conhost`).
- **Keeper**: on Windows, with ConPTY, a program of ours in a shell's console, which starts the shell
  and says what goes on there, as only a program in it can know.
- **App**: `console` itself: it opens the windows, serves the page, and relays
  each session to it. VS Code's extension is in its place there.
- **Host**: the machine the shells are on; often this one. Not a process. (In
  `web/src`, a controller's `host` is Lit's word, for the element it's part of.)

## What's shown

- **Console**: the commands and the prompt, in a tab or in VS Code: the element
  `<rag-console>`. Also the program, and the project.
- **Command**: one thing run at the prompt: its input, its output, and how it
  ended. What the shell itself writes between two is kept as one too, with id 0.
- **Cell**: a part of one, with an icon in the gutter: its input, or a run of its
  output from one stream. So a command has several. In the protocol, only output
  is in cells, and what's typed to a running program is output, from `stdin`.
- **Live** and **final** lines: those at the end of the last cell, which the program
  can still change, and those before, which it can't.
- **Block**: so many of a cell's final lines, which the client loads and lets go
  together, as they're scrolled to and away from (`web/src/console/output.js`).
- **Footer**: rows a program keeps at the bottom, as `apt` does for its progress
  bar. It's after a command's cells, and isn't one.
- **Prompt**: where commands are typed. Also what a program asks with ("Name: ").
- **Full screen**, of a program: it has taken over the terminal, as `vim` does, and
  xterm.js draws it. **Fullscreen**, one word, is the window's.
- **Reads keys**: a program that's given each key as it's typed (`raw` in the
  client), and not whole lines from the prompt.
- **Page**: the web page. A **paged** output is one that went to `$PAGER`, and is read
  as it's scrolled to. (`page`, of a cell in the protocol, is one after a form
  feed.)
- **Note**: something said for a moment ("Copied"), in a `<rag-toast>`.

## Who's connected

- **Client**: what shows a session, and types to it: a tab, or a console in VS
  Code. A session can have several, or none.
- **Active client**: the last that used the shell. The terminal has its size and
  colors, and it answers what programs ask of a terminal.
- **Attach**: to show a session that's running. **Detach**: to leave one running,
  till it's ended. A **detached** session is one with no client; one whose client
  just closed is **closing** instead, and ends in a minute.
- **Private**: a session the app doesn't list, and that ends soon after its client
  goes, however that was. VS Code's are, unless they're **kept**, which is the
  opposite.

- **Activity**: what a session is doing, and whether it needs the user: `working`,
  `blocked`, `done`, `error` or `idle` ([activity.md](activity.md)).

## In the app

- **Window**: one of the app's own, or a browser's without tabs or an address
  bar, which looks the same. Not a **browser's tab**, which has less.
- **Place**: where a console's shell is, or is to start: a host, and a folder or
  a session there (`web/src/app/app-protocol.d.ts`).
- **Action**: what the user can have the UI do, by a key, a menu or the palette.
  Not a command, which is the shell's.
- **Palette**: the list of actions, sessions and hosts, on Ctrl-Shift-P. It's a
  `<rag-picker>`, as the shorter lists under buttons are.
- **Phone**: one that's **paired**: it was given a **key** of its own, for a **code**
  that the app showed. It has a page of its own too (`web/src/phone`).
- **Panel**: at the side of a tab's console, for a file, the shell's variables or the agent.
- **Tab**: one of a window's: a console, or a conversation with an agent.
- **Pane**: tabs, one of which is shown. A window is one, or split into two, side by side.
- **Sidebar**: the sessions button's list, at the window's side beside the console.
- **View**: a tab with something of another's, to look at beside it, such as a command's output.
- **Agent**: a coding agent, such as Claude, that runs on the shell's host and
  is talked to in a tab. It's a session of its own, as a shell is. A **conversation** with one (ACP's
  session) is **turns**: a question, and all the agent does about it. Its **mode** is how much it does without asking.
