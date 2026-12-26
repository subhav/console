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

After a first try of what's built. Only mocked up, by `mock-agent-long.mjs`.

**A tab shows a conversation; it isn't the agent.** The agent keeps its
conversations, and we keep none. Claude's adapter can read one, and follow it,
without starting Claude (`_session/read`). So looking would start none, and
only asking would. One that has to go on without a tab is for `claude rc`.

**Long questions.** What's asked is often a page, and a question stays at the top
as its answer scrolls, as a command does. So it covers the answer:

![Now](images/agent-long-now.png)

One of more than four lines would show its start, not in bold, and once it's
scrolled past, a line:

![A long question](images/agent-long.png)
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
