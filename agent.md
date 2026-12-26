# Agents

A coding agent in a tab of its own is built, on `claude/acp`: a page to read, like
agents' on the web. So is `console log`, and "Copy for an agent" on a command. That
branch's `notes/agent.md` says how they work, and what they lack. Here is what isn't
built, and what was tried or passed over. Earlier drafts and their pictures are in
this branch's history, up to 14547ff.

What has been decided for all of it:

- It stays small, and doesn't compete with whole agent apps. No worktrees, MCP
  settings, or suggestions nobody asked for.
- Only agents on the shell's own host.
- A tab shows a conversation; it isn't the agent. The agent keeps its
  conversations, and one that has to go on without a tab is for `claude rc`.
- The prompt never guesses whether something is a command or English.
- An agent doesn't run commands in the user's shell: it would change its folder and
  variables, fill its history, and wait whenever they run something.

## An overview

A panel for the window, by a button in the toolbar, whichever tab is in front. It
isn't a conversation: it has what matters when one isn't looking at them, and starts
one.

![Nothing going on](images/agent-overview-idle.png)
![One](images/agent-overview-one.png)
![Several](images/agent-overview-several.png)

**Parked until there's a better reason for it.** With one agent, its tab says most of
this already. With several, one probably has them in `claude rc`, which it knows
little of. What's missing is something it does that neither does, not a better
drawing. Two things might be it:

- what waits for one, answered from any tab, for agents and for shells' programs;
- what has changed in the folder, whoever changed it.

To find out first: how it's told of changes without asking git all the time, and
which of `claude rc`'s conversations are going on.

## An agent in a shell of its own

It may be worth more than looking through what an agent ran: it works in a session
of ours, as a tab, to watch, type in, and take over. Whether Claude and Codex can be
had to run their commands in one hasn't been looked into.

## In the tab

By `mock-agent-long.mjs`.

**What nobody typed**, such as that a command in the background has finished, comes
as a question too. It would be a line that unfolds. How to tell it from what the user
typed, over ACP, isn't known.

![Notices](images/agent-notices.png)

**One that's open elsewhere** is shown as it goes, with no prompt, and the list says
which are open. Looking would start no agent. Claude's adapter can follow one
(`_session/read`, not tried), but says which are open only in a list it has for
JetBrains' client.

![Open elsewhere](images/agent-elsewhere.png)
![The list](images/agent-list.png)

## What an agent sends

What the page was designed around: what comes, and what one does with it. It's from
the code of Claude's adapter (0.119.2) and Codex's (2.18.0), and how often is from
one long conversation with Claude.

| What | How often | What one does with it |
|---|---|---|
| The answer | one a turn, about 280 words; 78% have lists, 14% tables | reads it, comes back to it |
| What needs one: leave, a choice, a plan | rare | acts, or it's stuck |
| What's made: changes, files, images | some | reviews, keeps |
| Progress | 2,300, about 21 words | glances |
| Steps: commands, reads, searches | 8,400; up to 147 a turn | nothing, unless one's wrong |
| Status: a to-do list, what's in the background | always | looks now and then |
| Events: stopped, compacted, reports nobody typed | rare | knows of it |

## Passed over

- **A panel beside a shell**, with a conversation about its commands. It was built,
  and taken out for something simpler (after 1131a0a on `claude/acp`). A reference
  pasted to any agent may be all that's needed.
- **In the same shell**, with a prompt that says who's listening. One has to look at
  it before typing.
- **Two other layouts**, by `mock-agent-layouts.mjs`: what has one answer at a time
  set beside the conversation, and a console's gutters and commands. The second is
  familiar here, but it gives most of the room to what one reads least.

![Two areas](images/agent-layout-areas-claude.png)
![A console](images/agent-layout-console-claude.png)
