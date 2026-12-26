# An agent beside the shell

A coding agent, such as Claude, in the console, over
[ACP](https://agentclientprotocol.com). Its turn is much like one of our
commands: a whole prompt is sent, output streams back, and it ends. So
interrupting, folding, finding and reattaching would carry over.

It should stay small, and not compete with whole agent apps. It's worth
having for what starts from a command: a failed build, a confusing log.

![Three places for an agent](images/agent.png)

In all three, what you and the agent say is in the interface's font, and
commands and code are in monospace: the font tells you who's talking.

1. **A tab of its own.** A question is a cell, the reply its output, and a
   request for permission is the yellow row of a program that waits for
   input. It reuses the most, but is a whole agent app.
2. **A panel beside the shell.** "Ask Claude" on a command gives it that
   command and its output. It can suggest a command, which "To prompt"
   puts in the prompt, to run or not.
3. **In the same shell.** The prompt's label says who's listening. It's the
   prettiest, but you have to look at the label before you type.

**Leaning to the panel.** It starts from a command, which is the part only
the console can do. If at first it only explains and suggests, it needs
no permission buttons and no diffs.

## Whatever the place

- The prompt never guesses whether something is a command or English.
- The agent runs on the host, beside the shell, so ssh works too.
- The console stays out of logging in: if you aren't, it says to run the
  agent's own program in a shell.
- Left out: several agents at once, worktrees, reviewing diffs, MCP
  settings, suggestions nobody asked for.
- New work: drawing Markdown, and a second kind of session.

## Which agent, and where it comes from

The panel has been prototyped (`claude/acp`), and it left this open: a
conversation starts from nowhere, and knows nothing of the one the user has had
going for days. Only agents on the shell's own host are considered.

![Asking from a command](images/agent-ask.png)

A command's button says who can be asked: a new agent, a conversation that's
open here, or one that's elsewhere, by a reference to paste
(`console log`, built on `claude/log`).

![The panel, before anything is asked](images/agent-start.png)

The panel starts with a choice: a new conversation, or one of the agent's
own in this folder, which ACP lists (`session/list`). The picture says it's gone on
from as a copy; since then, it's the conversation itself, unless another program
has it open.

![A tab](images/agent-tab.png)

A tab of its own is worth its work only if it's better than the agent's own TUI:
what the agent runs is a command as ours are, with its status and time, folded,
searched, and its files linked. A tab and the panel would show one conversation
in two places, and share all but the layout. The agent still runs its commands
itself, so its output comes as the agent gives it, and they can't be typed to.

How a tab starts, asks, and holds a long conversation:

![A new tab](images/agent-tab-start.png)
![Asking for permission](images/agent-tab-permission.png)
![A long conversation](images/agent-tab-long.png)
![Following one that's elsewhere](images/agent-tab-follow.png)

- A question is a command: `>` is what the user asked, `<` what the agent said,
  with the time it took. What it did in between folds to a line once it's done.
- Permission is asked for where the command would be, not in a dialog.
- ACP stops a whole turn, not one command of it, so only the question has Stop.
- Its list of conversations doesn't say which are open elsewhere.
- The first three are built, with the panel and a command's button, on
  `claude/acp` (its `notes/agent.md`), and tried with a stand-in for the agent.
  Following one that's elsewhere isn't.
- Not known yet: whether a command's output comes as it runs, and whether
  following a conversation (`_session/read`, Claude's adapter's own) works.

`mock-agent.mjs` and `mock-agent-tab.mjs` draw these, on `claude/acp`.

## Making the tab feel at home

After a first try of what's built. Mocked up by `mock-agent-long.mjs`, and only the
first of it is built.

**A tab shows a conversation; it isn't the agent.** The agent keeps its
conversations, and we keep none. Claude's adapter can read one, and follow it,
without starting Claude (`_session/read`). So looking would start none, and
only asking would. One that has to go on without a tab is for `claude rc`.

**Long questions.** What's asked is often a page, and a question stays at the top
as its answer scrolls, as a command does. So it covers the answer:

![Now](images/agent-long-now.png)

Decided, and built on `claude/acp`: it's shown whole, not folded, and once it's
scrolled past, as a line:

![Scrolled past](images/agent-long-scrolled.png)

**What nobody typed**, such as that a command in the background has finished, or
another agent's report, comes as a question too. It would be a line that unfolds:

![Notices](images/agent-notices.png)

**A long paste** is kept apart from what's typed, as a command that's asked about is:

![A draft](images/agent-draft.png)

**One that's open elsewhere** is shown as it goes, with no prompt, and the list
says which are open:

![Open elsewhere](images/agent-elsewhere.png)
![The list](images/agent-list.png)

- To try before it's built: following, and whether `claude rc` says what it has
  open where Claude's adapter looks.
- Claude's adapter says which are open only in a list it has for JetBrains' client.
- How to tell what nobody typed from what the user did, over ACP, isn't known.

## What an agent sends, and three layouts for it

A console's cells may not be right for a conversation. They suit what an agent
sends most of and one reads least. By what one does with each, from the code of
Claude's adapter (0.119.2) and Codex's (2.18.0), neither tried; how often is from
one long conversation with Claude:

| What | How often | What one does with it |
|---|---|---|
| The answer | one a turn, about 280 words; 78% have lists, 14% tables | reads it, comes back to it |
| What needs one: leave, a choice, a plan | rare | acts, or it's stuck |
| What's made: changes, files, images | some | reviews, keeps |
| Progress | 2,300, about 21 words | glances |
| Steps: commands, reads, searches | 8,400; up to 147 a turn | nothing, unless one's wrong |
| Status: a to-do list, what's in the background | always | looks now and then |
| Events: stopped, compacted, reports nobody typed | rare | knows of it |

Its thinking isn't shown.

- **Neither says which message is the answer** (Codex's does, but only to JetBrains'
  client). So what's said looks the same from the start, and mustn't jump once it
  turns out to be the answer.
- Both ask questions with choices, as forms, of a client that says it has them
  (`elicitation`). Ours doesn't yet, so Claude can't ask and Codex gets no answer.
  Some of Codex's don't stop its work.
- Codex reads with shell commands; its adapter says of the simple ones that they
  read or search. So go by a step's kind.

The same task by each, as it works and once it's done, by
`mock-agent-layouts.mjs`. One layout does for both, so later mockups needn't show
each.

**The document is the one to go with**: it's simple, and what people know from
agents on the web. The console's structure is familiar, but looking through all an
agent ran has little value by itself. It may have some if the agent worked in a
real shell session of ours, to watch, type in and take over: whether Claude and
Codex can be had to isn't known.

**A document**: a column to read, and what was done is a line.

![Document, Claude](images/agent-layout-document-claude.png)
![Document, Codex](images/agent-layout-document-codex.png)

**Two areas**: only what's said is in the conversation. What has one answer at a
time (now, to do, changes) is beside it.

![Two areas, Claude](images/agent-layout-areas-claude.png)
![Two areas, Codex](images/agent-layout-areas-codex.png)

**The console, improved**: gutters and commands, with the answer set apart.

![Console, Claude](images/agent-layout-console-claude.png)
![Console, Codex](images/agent-layout-console-codex.png)

## An overview

A panel for the window, by a button in the toolbar, whichever tab is in front. It
isn't a conversation, as the panel beside a shell is: those are in tabs. It has what
matters when one isn't looking at them, and starts one. Mocked up by
`mock-agent-overview.mjs`, and not decided.

![Nothing going on](images/agent-overview-idle.png)
![One](images/agent-overview-one.png)
![Several](images/agent-overview-several.png)

- What's typed at the top begins a conversation in a tab, in the folder of the tab
  in front.
- What waits for one is answered there. The button counts it.
- Changes are the folder's, whoever made them; not a git client.
- With one agent, its tab says most of this already.
- To find out: how it's told of changes without asking git all the time, and which
  of `claude rc`'s conversations are going on.

## Reading the console

Another way round: the agent stays where it is, and can look at the
console. We know each command, its folder, status and time, and its stdout
from its stderr, where tools that read tmux have only a screen of text.

- `console log SESSION` lists what was run in a session, and
  `console log SESSION/COMMAND` prints one with its output. It's built, on
  `claude/log`.
  An agent that can run commands needs nothing else; an MCP server could
  wrap it later.
- It returns only what's asked for, as output can hold secrets and goes to
  the agent's provider.
- Reading only prevents accidents. It's no security boundary: a program
  running as you can already type into a session.

**Not running commands in your shell.** The agent would change its folder
and variables, fill its history, and wait whenever you run something. It
could put a command in your prompt, or start a long one in a session of
its own that you can open.
