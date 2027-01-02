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
- An agent runs commands in a shell of ours only if it's one both use: the user's, once
  shared, or one it starts that the user can go on in. For its own use it has its
  own tool, or tmux.

## Launching, not managing

The console is where one runs things and sees what they did; an IDE is where one changes
files. An agent is something one runs: it starts in a folder on a host, works for a while,
may need an answer, and is done. So:

- Reading a file fits, when something that ran named it, and so do an agent's edits. A
  tree of files, searching a project, and editing don't.
- What to work out is how one gets from a folder to an agent, or back to an earlier
  conversation: **the new agent tab**. It would list the conversations of a folder, or of
  all, from each provider, and one picks the provider as one starts. The model is chosen by
  the prompt, as it's the conversation's own (ACP's `configOptions`).
- [Shortcuts](shortcuts.md#pinned-in-the-sidebar) are the other half: a project's folder, at hand.
- Side by side is mostly for an agent and a console.

Not drawn yet. Whether an agent outlives its tab matters most to it.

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

[A sidebar](sidebar.md) may do for the first: a list of the sessions put aside, agents'
among them, that says which need one.

## Beside a shell

Mostly one asks for advice on a project, not about a command that failed. So what
matters is how fast one gets to an agent and back, with both in sight. The first
three ideas each had the agent belong to something: an app of its own, the shell, or
the prompt.

![The first three](images/agent.png)

Not decided, by `mock-agent-beside.mjs` (for `claude/acp`):

![Side by side, and over a shell](images/agent-beside.png)

- **Two tabs side by side**, as browsers have them. Neither belongs to the other, and
  it isn't about agents: two shells can be too. Two at most, not tiles. Drawn since, with
  a tab bar for each: [Side by side](sidebar.md#side-by-side).
- **What's beside it is what it sees.** An agent can read the shell it's beside, and
  says so by its prompt; "Shell" on a command puts it in that shell's prompt. Apart,
  neither. So nothing is shared, stopped, or pasted.
- **A question over whatever is there**, by a key: for a short one. It's an ordinary
  conversation, which can be opened beside or as a tab.
- To find out: a window too narrow for two, and which half the address bar is about.

## A shell shared with an agent

Put aside while the above is thought through, which may do for most of it.

The user hands over a shell as it is, with its folder, variables and logins. The agent
runs commands in it, and the user goes on from there. Both see one transcript.

- `console log REF` reads it, `console run -in REF 'cmd'` runs a command there, and
  `console run 'cmd'` does so in a new tab. Any agent can use them.
- Sharing is apart from "Copy for an agent", so that showing an error doesn't give the
  shell away. It isn't a security boundary: the agent runs as the user. It's against
  accidents, and `console run` refuses a shell that isn't shared.
- If a command is running, the other waits. Either can interrupt it.
- What says so, by `mock-agent-shared.mjs`: on the tab, by the prompt, and on each
  command of the agent's.

![What says that it's shared](images/agent-shared.png)

**In place of the agent's own shell tool** it could be had too, from the adapters' code
(not tried). Claude's (0.119.2) takes `disallowedTools` with a new session, by
`_meta.claudeCode.options`; both take a client's MCP servers, over the ACP connection
itself. Codex's (2.18.0) has no such setting for one session, only `CODEX_CONFIG` for
all, and whether that turns its shell off isn't known. But it's only for agents we
start, not `claude rc`; a turn can be over 100 commands, which would bury the user's own;
and it loses the agent's rules for which commands to ask about, and its sandbox.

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

## Where the adapters come from

Now the user installs each with npm, on every host they'd have an agent on. Not bundled, and
it needn't be:

- Claude's (0.120.1) is small itself, 4 MB, but brings a Claude Code of its own, 326 MB, under
  Anthropic's license and not a free one. Codex's (2.18.0) is 2.5 MB, and brings a Codex.
- Both can use the one the user has instead: `CLAUDE_CODE_EXECUTABLE`, `CODEX_PATH`, and
  `npm install --omit=optional`. Each says the oldest it takes. That's also the one they've
  signed in to, and keep up to date.
- They change often. One that came with the console would be as old as the console.
- They run on the host, so a bundle would have to be sent to each.

So: **an install button**, by which agents one has. The new agent tab looks for `claude` and
`codex` on the host, and offers those. One that has no adapter there has a button that installs
it, in the console's own folder on the host (not with `-g`), at a version we've tried, for
the user's own Claude or Codex. An agent one doesn't have isn't offered. With Node 22 there, it's
by npm. Without, Claude's has builds for each system that need no Node. They come with a whole
Claude, which the button would leave out, as the user's own is used.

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
