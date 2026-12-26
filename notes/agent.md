# Agents (a prototype)

A coding agent on the shell's host, talked to in the console's own terms: a
question is a command (`>`), the answer its output (`<`), and what the agent
runs or changes for it is a command within that. An agent in a terminal's screen
is just what a console is to get away from.

It's any program that speaks the [Agent Client Protocol](https://agentclientprotocol.com)
(ACP), version 1: JSON-RPC on its stdin and stdout, a message a line. `-agent`
says which; it's `claude-agent-acp` if nothing does:

```bash
npm install -g @agentclientprotocol/claude-agent-acp
```

## Where one is

- **In a tab**: "New agent tab" starts one in the folder of the tab in front. It
  lists the conversations there have been in that folder, whichever program they
  were in: Up and Enter opens one.
- **Beside a shell**, in its panel, for what starts from a command: a failed
  build, a confusing log. There, a command the agent suggests can go to the prompt,
  to run or not. The conversation can move to a tab.
- A finished command has a button that lists who can be asked about it: a new
  agent, beside the shell, or in a tab if there's a conversation there already;
  each conversation that's open; or one that isn't here, by a reference to paste
  (`console log`, in [windows and sessions](windows-and-sessions.md)).

## Its parts

- `cmd/console/server/agent.go` runs it, on the shell's host, as one more thing
  a stream of the mux may ask for ("agent"). It's run by the user's login shell,
  for the `$PATH` that npm and the like need, and which ssh doesn't give the mux.
  First it says which folder that's in, as the one asked for may be gone.
- `cmd/console/app/agent.go` relays it to a WebSocket (`/agent`).
- `web/src/agent.js` is the client, and all that knows ACP: neither the server nor
  the app reads its messages. An `Agent` is one connection at a time, and the
  conversation shown, as turns.
- `web/src/agent-work.js` says what of a turn is shown, and what is folded.
- `web/src/agent-view.js` draws it, with a console's cells (`app.css`, and
  `agent.css`), and `markdown.js` what the agent writes, with Marked's lexer and our
  own elements: no HTML is made of its text.
- `agent-tab.js` has it in a tab, and `console-tab.js` in a panel. The console
  knows only that something may be asked about a command
  (`ConsoleElement.askAbout`), and can be offered one (`offer`).

The session protocol has nothing of it.

## Conversations

- **The agent keeps them.** Each tab, and each panel, has an agent process of its
  own, which ends with it. A reload, a lost connection, or another window starts one
  again, which loads the conversation by its id (`session/load`); a turn that was
  going on has stopped.
- **One from Recent is gone on with, not copied**, so a terminal's Claude Code and
  the console can take turns at one. An agent reads a conversation only as it
  starts, so when the prompt is focused, and before a question is asked, we ask when
  the conversation last changed (`updatedAt`, in `session/list`). If that isn't when
  it did for us, another program has gone on with it, and the agent is started again
  to read it. That stops what it left running in the background. Claude's
  `updatedAt` is its file's time, so something it writes there late, without a word,
  starts it again for nothing.
- **One that another program has open is refused**, as two at once would each write
  their own, and one's part may be lost. Claude Code notes what each of its processes
  has open, and Claude's adapter looks there, for a client that asks it to
  (`sessionWriterGuard`, an extension of JetBrains'). `claude rc` is such a program,
  for as long as it has the conversation open. The adapter then takes us for
  JetBrains' client, for which any command that failed has exit status 1: so we say
  that it failed, and not with what.
- An agent that can't list or load them has no Recent, and a new conversation after
  a reload.

## What's shown

- The prompt follows the conversation, and once that fills the view, stays a quarter
  up from its end, as a shell's does.
- A question is shown whole, on gray. As its answer scrolls, only a line of it stays at the
  top, and that only once the rest has scrolled away.
- As it works: the last it said, and up to three commands or changes since; what's
  before that, and what it only read or searched, is a line: "Read 22 files, edited
  9, ran 31 commands". Once it's done: that line, and the answer. All of it is there
  to unfold.
- A command's output is its last eight lines, and a change its first 24, with a line
  that shows the rest. Output is an extension of Claude's and others'
  (`terminal_output`, in `_meta`), or without it, a block of code. It's text without
  its colors, but with the same marks as a console's (`line.js`).
- What it needs allowed is asked where it says what that is, with its own answers.
  Enter never allows. What's typed instead refuses, and is asked.
- What's asked as it works waits, and can be taken back. Stopping (Esc, Ctrl-C or
  the button) gives it back to the prompt.

## What it's told, and may do

- A command goes with a question if the user chose it, with its folder, its exit
  status, and the last 10,000 characters of its output (100,000, if it couldn't read
  the rest), as an embedded resource, or as text for an agent that takes none.
- **What else the user ran, it reads by itself**, with `console log`
  ([windows and sessions](windows-and-sessions.md)), as any agent there can. The first
  question from a shell, beside it or about a command of it, says how
  (`Agent.introduce`), and to do so only if the question needs it. So it may see all
  that the shell has shown. For the agent it's a command like others, allowed as its
  mode has it. One that only reads is shown as "Read from your shell: go test ./...";
  one that does anything more is shown as it is, as is any that waits to be allowed
  (`readOf`). An agent tab, with no shell beside it, isn't told till it's asked about a
  command. There's no MCP server for it: that would need setting up, and say no more.
- It has the host's files and programs by itself; the console offers it no
  terminals or files (ACP's client capabilities). It doesn't use the user's shell.
- When it asks is up to its mode, which it names, and starts in as it's set up:
  Claude's may be one that asks nothing.
- The console has no part in signing in. If it isn't, the view says to use its
  own program.

## What's not done

- **It works only as long as its tab is there.** To go on with the window closed, it
  would be kept by the mux, or be a session as shells' are.
- One that's going on in another program is shown as it was, and doesn't follow.
  Claude's adapter has a way to (`_session/read`), which hasn't been tried.
- Find doesn't look in a conversation, and files it names aren't links.
- Its thoughts, plans and slash commands aren't shown, nor a choice of model; and
  questions it has for the user, other than what to allow, are refused.
- When an old turn was, or how long it took, isn't known: ACP doesn't say.
- VS Code hasn't got it, and has agents of its own.
- It has been tried with a stand-in (`web/e2e/fake-agent.js`), written from the
  protocol and the code of Claude's adapter (0.119.2). That itself has only been
  taken as far as opening a conversation.
