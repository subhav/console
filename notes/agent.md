# Agents (an experiment)

Off, unless it's turned on in [Settings](settings.md), under Experiments.

A coding agent on the shell's host, in a tab of its own: a page to read, as agents
on the web are, in place of a terminal's screen, which is just what a console is to
get away from.

It's any program that speaks the [Agent Client Protocol](https://agentclientprotocol.com)
(ACP), version 1: JSON-RPC on its stdin and stdout, a message a line. `-agent`
says which; it's `claude-agent-acp` if nothing does:

```bash
npm install -g @agentclientprotocol/claude-agent-acp
```

"New agent tab" starts one in the folder of the tab in front. It lists the
conversations there have been in that folder, whichever program they were in: Up and
Enter opens one.

**It can read the shell beside it**, in the window's other pane ([layout](layout.md)), if it's on
the same host. The shell is named by its prompt for as long as it's there; the first
question then has with it how to read it (`shellToRead`, `console log`), as a file would go,
and is shown with it. The agent runs that when it has reason to, under its own rules of what it asks
first, and sees what's been run since, too. The user can take it off before that's sent. It's
told, not let in: one that has been told can still read the shell once they're moved
apart, as any program of the user's can. It isn't told how to run anything there.

**Otherwise it knows nothing of the shells.** "Copy for an agent", on a command, copies a
reference (`console log`, in [windows and sessions](windows-and-sessions.md)), which
one pastes to any agent on the host, this or another. There was more: a conversation
in a panel beside a shell, a menu on each command of whom to ask about it, commands
that went to the prompt, and an agent told how to read the shell by itself. It was
taken out (after 1131a0a) for a simpler thing to build on.

## Its parts

- `cmd/console/server/agent.go` runs it, on the shell's host, as a session: a process
  of its own, with a socket, as a shell's has (`runs`, in `session.go`). It's run by the
  user's login shell, for the `$PATH` that npm and the like need, and which ssh
  doesn't give the mux. The app relays it as any session.
- The session keeps all that's said, both ways, in memory, and tells it to each client that
  comes (`agentSaid`), then that that's all ("live"), and from then on what's said as it
  is. What a client says is told to all, itself too. So a client that was away for a
  while, one that has only come, and one that was there all along show the same.
  Of ACP, it knows only what the list of sessions needs (`agentTalk`): the conversation, its
  title, and whether it works, waits for the user, or is done.
- `web/src/agent/agent.js` is the client, and all else that knows ACP. An `Agent` heeds what
  was said alone (`told`, `hears`): what it says
  itself counts once it's told of it. What it's to say next is by how things then are
  (`next`), so it's no matter who began something, or whether they're still there. What it
  asks only for itself, such as what conversations there have been, has an ID that starts
  with `~`, and isn't kept. The app relays it all unread, but for a word of ours that the
  session has been used, and so is one to keep as its window closes (`relay.go`).
- `web/src/agent/conversation.js` is the conversation shown, as turns: what's drawn, and
  what waits for the user. It knows the agent's updates, but not of requests, sessions or
  connections.
- `web/src/agent/view.js` draws it, `agent/work.js` says what of a turn is shown and
  what is folded, and `agent/edits.js` shows what was changed, in the panel. What
  the agent ran is drawn with a console's cells (`app.css`, and `agent.css`).
- `text-finder.js` finds in it, with the bar of a console's find.
- `agent/files.js` reads what goes with a question, and `agent/form.js` a form the
  agent asks for.
- `markdown.js` draws what the agent writes, with Marked's lexer and our own
  elements: no HTML is made of its text.
- `agent-tab.js` has it in a tab.

The shells' protocol has nothing of it.

## Conversations

- **It goes on without its tab**, as a shell does: through a reload, a lost connection, a
  move to another window, or detached. It's listed with the other sessions, by
  the conversation's title and what it's up to. Closing the tab ends it, a minute later,
  unless that's opened again; and what it was doing.
- **It stays in its folder.** One gone to, by the address, has a new conversation, in a
  new tab, and the list of folders says so (`goesIn`); but if nothing's been asked yet,
  this one goes there. So it is with another conversation, too, so that going to one never
  stops what's going on; one that's open somewhere is gone to there.
- **It's in the address, after its folder**, as a file is in a file manager. A click on it
  lists the others there, which its name is replaced to find.
- **They're found from a shell's address too**, with no agent started. Before anything's
  typed, its folder's latest are after the recent folders, if it has any. A name that's typed
  finds them in any folder; and from the host's button, on any host, in a window there.
  They're under one heading, with where each is.
- **A space after a folder searches its conversations**, by what was said in them: `~/src
  expired`, or a space by itself, for this one. It's as a browser's space after a site's
  keyword, as Tab completes folders, and after the slash that leaves. With a folder
  selected by the arrow keys, or a shortcut on this host, it searches that one's. Backspace goes back. A folder whose name goes on after
  the space comes first. What's shown with each is the first message that has every word
  typed; choosing it finds that in the conversation. What tools did isn't searched.
- **The host reads the agent's files for that** (`host/conversations.go`), as the protocol
  can't search, and only lists what it's asked once an agent has been started. So it's by agent, as
  programs' history files are; only Claude's are known (`host/claude.go`). Nothing is
  kept of it on the host. Listing takes a millisecond or so for each conversation, and
  looking through all of a huge one (800 MB) under a second; typing more ends a search.
- **The app keeps a list of them** (`conversations.json`, beside `folders.json`;
  `conversations.go`), for other hosts' names: 500 for a host, by their folders and titles.
  It's as hosts last said, when the address is opened, or as agents do, which is how those of
  one we don't know are found. One the user takes out, by its × or
  Shift-Delete, is only out of that list: the agent still has it, and it's still
  under Recent in a new tab. It's back once it has been gone on with.
- **The agent keeps the conversations**, so one can be gone on with after it has
  ended: it's started again, and loads that by its id (`session/load`).
  If one picked from Recent goes on in a session, that's gone to, in place of
  another agent at it.
- **Several clients may be at one**, as at a shell: any may ask, and answer.
- **One from Recent is gone on with, not copied**, so a terminal's Claude Code and
  the console can take turns at one. An agent reads a conversation only as it
  starts, so when the prompt is focused, and before a question is asked, we ask when
  the conversation last changed (`updatedAt`, in `session/list`). If that isn't when
  it did for us, another program has gone on with it, and the agent is started again
  to read it. That stops what it left running in the background. Claude's
  `updatedAt` is its file's time, so something it writes there late, without a word,
  starts it again for nothing.
- **Two programs at one at the same time isn't prevented**, and one's part may be
  lost, as with two terminals. It's to be dealt with later. Codex's adapter refuses
  one that's open elsewhere, and we say so. Claude's does only for JetBrains' client
  (`sessionWriterGuard`); asking for that has it take us for that client in all else,
  too, with no exit statuses but 1.
- **It may be asked things elsewhere, through the same agent**: `/remote-control` has
  Claude's be on the web and a phone too (for good: `remoteControlAtStartup`, in its
  own settings). The adapter tells us of them as they come, so such a question is
  shown as one of ours, and what it needs allowed can be, here too. It doesn't say
  when that turn is done, so the tab doesn't say that one is going on, nor can it be
  stopped from here, but as something it asks is answered. One asked while ours is
  being answered is shown after it, and what's said from then on under that, as it
  isn't said which it's an answer to. From then on the agent
  isn't started again to read what's new, as that would end the sharing. It's from the adapter's code, and not tried with a real Claude yet.
- An agent that can't list or load them has no Recent, and a new conversation once it has
  ended.

## What's shown

- The prompt follows the conversation, and once that fills the view, stays a quarter
  up from its end, as a shell's does.
- A question is shown whole, on gray. As its answer scrolls, only a line of it stays at the
  top, and that only once the rest has scrolled away.
- As it works: the last it said, lines for what it has done before and since ("Read
  22 files, edited 9, ran 31 commands"), and what it's doing now, with a button to
  stop it. If it says what it plans, that's the step it's at, and unfolds to them all.
  Once it's done: one such line, and the answer. All it did is there to unfold, and
  what it thought, if it says: Claude's newer models mostly don't.
- Then the files it changed, and by how much; Review shows the changes in the
  panel, in the order they were made. They're what its own tools say they changed:
  not what a command did, and a line changed twice counts twice.
- A command's output is its last eight lines, and a change its first 24, with a line
  that shows the rest. Output is an extension of Claude's and others'
  (`terminal_output`, in `_meta`), or without it, a block of code. It's text without
  its colors, but with the same marks as a console's (`line.js`).
- What it needs of the user is in a yellow box: something to allow, with its own
  answers, or a form (`elicitation/create`), which Claude's and Codex's have for
  questions with answers to choose from. If that's one choice, a click answers it, and
  what's typed in the prompt does if the form has a field for it. Enter never allows. What's
  typed otherwise calls off what it asked, and is asked instead. Or it's a page to
  open, as to sign in to something it uses: its whole address is shown, and it's
  opened in the user's browser, by a click only, as a link in a console is, so that
  one of another host gets there.
- Its model and effort are chosen by the prompt, if there's more than one of each; and
  its mode, which is what it may do by itself, in the address, after the repo's branch: that's
  about where it is, not what's asked next. A phone has no address, so it's by the
  prompt there. They're words till pressed, and their lists are as the platform's menus
  are (`flatDropDown`). They're what it says it has (`configOptions`, or else its modes). What else it
  has, such as Claude's fast mode, is by its commands. What's chosen is for the
  conversation, and is chosen again if the agent is started again for that, but not
  if the page was reloaded since.
- How full its memory is (`usage_update`) is there too, once that's half.
- **Its commands are listed as one is typed**, after a / at the start. Enter asks one, or
  has it in the prompt if something may go with it, as Tab always does.
- Find looks in what's shown: not in what's folded, nor in the files beside it.
- What's asked as it works waits, and can be taken back. Stopping (Esc, Ctrl-C or
  the button) gives it back to the prompt.

## What goes with a question

- **Files of the user's own machine**: chosen, dropped anywhere in the tab, or
  pasted. The agent gets what's in them, not a path, as it may be on another machine.
  Texts up to 400 kB go as embedded resources (`console:file/NAME`), or as text for an
  agent that takes none; pictures as pictures, made smaller if models wouldn't take
  them. Nothing else does: one says so, as agents can't be relied on to. Files on the
  host only need naming.
- **A paste of more than 30 lines, or 3,000 characters,** is a file too, so that the
  question can be seen. It's the agent's to read as any file: instructions that long
  are better typed, or in a file on the host.
- They're there again when the conversation is, by how the agents keep them (`partOf`):
  but for the names of pictures, which they don't.

## Files it names

- They open as those in a shell's output do, by the same code (`tab.js`), as they're
  the host's: they aren't asked for on the agent's connection, which has only ACP,
  after what's said of the host and of the agent's folder.
- A link in Markdown that isn't to the web is to a file. So is code that has the
  name of one it has read or changed, wherever that is; or has a line, or a folder
  and an extension (`agent/links.js`). Others, such as `os.Exit`, only look like one.
  None is looked for till it's clicked.
- What it read is a link, and so are places in what its commands print, which are
  taken to be from the conversation's folder.

## Pictures of the agent's

- **What it looked at, or a tool gave it,** is by that step, and small. While that's
  folded they stay under its line, the last six, as they're often what it was for.
  One that's part of what it says is larger. All open in the panel.
- They come as what's in them, or, some of Codex's, as a link with it all in
  its address. One that's only a path, as Codex's of a picture it views, isn't shown.
- **One on the web is a link.** To get it would tell its host, and an address that
  the agent was tricked into writing can have in it what it knows.

## What it's told, and may do

- The branch is the session's to say, as a shell's is (`session.RepoStatus`): as a client
  joins, and as the agent stops working, when it may have changed it. jj's takes running it,
  by the login shell, for its $PATH.
- It has the host's files and programs by itself; the console offers it no
  terminals or files (ACP's client capabilities). It doesn't use the user's shell.
- When it asks is up to its mode, which starts as it's set up: Claude's may be one that
  asks nothing.
- The console has no part in signing in. If it isn't, the view says to use its
  own program.

## What's not done

- What's kept of a session is kept whole: pictures, and other conversations that were opened
  in the same tab. A very long one may take a while to come to over a slow connection.
- One that's going on in another program is shown as it was, and doesn't follow.
  Claude's adapter has a way to (`_session/read`), which hasn't been tried.
- When an old turn was, or how long it took, isn't known: ACP doesn't say.
- VS Code hasn't got it, and has agents of its own.
- It has been tried with a stand-in (`web/e2e/fake-agent.js`), written from the
  protocol and the code of Claude's adapter (0.119.2). That itself has only been
  taken as far as opening a conversation. Forms are after the code of Codex's (2.18.0), too.
- Dropping and choosing files has been tried in Chromium, not in the app's own
  windows, whose WebViews do it by themselves.
