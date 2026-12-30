# The sidebar, and tabs side by side (an experiment)

Off, unless it's turned on in [Settings](settings.md), under Experiments. Then:

- **The tabs are under the bar on Windows too**, over the console they're of: the bar is
  the title bar, with the sidebar's button first. "Always show tab bar" says whether one
  tab alone has that row.
- **The sidebar** (`sidebar.js`), which the sessions button shows and hides in place of its
  list, has the host's sessions that *aren't in this window*: those in its tabs are there
  to see already. A click, or a drag, brings one in, and a tab dragged there is detached.
  Rows never reorder themselves, so they are where the user last saw them: the one put
  aside last is first. A dot is on one that needs the user, and on the button when it's
  closed.
- **The window can have two halves**, each with a strip of tabs: a tab dragged out of its
  strip, to the left or right third of the window, makes one there. The address bar is of
  the half with the focus. A half goes with its last tab.

Two is as many as there are. More would need a tree of splits, and a way to size and
rearrange those; two are only a number on each tab (`Tab.half`), and where they're divided.
If more are ever wanted, Lumino's dock panel is the thing to look at again: it was tried,
and ours kept for how its tabs feel, and for being the same strip with one half or two.

**Nothing's moved in the page** as a tab goes from half to half: all tabs' pages are in
`<main>`, and the style sheets place them by their class (`second`). So a console keeps
where it's scrolled to, and turning this off is only another set of rules.

**What's dragged is asked for once** (`drops.js`): a tab from a strip and a row from the
sidebar go to the same places, each of which shows that it would take it. A tab over the
middle of the window, or out of it, gets a window of its own, as without this.

A tab that's shown but whose half hasn't the focus is of the class `aside`: like those
`behind`, its console leaves the window's keys alone.

What a tab with a session, such as an agent's, that's put aside does isn't settled: only
consoles can be.
