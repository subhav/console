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

## Reading the console

Another way round: the agent stays where it is, and can look at the
console. We know each command, its folder, status and time, and its stdout
from its stderr, where tools that read tmux have only a screen of text.

- `console log` would list a session's last commands, and
  `console log -last-failed` print the last that failed, with its output.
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
