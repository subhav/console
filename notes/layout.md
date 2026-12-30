# The sidebar, and tabs side by side (an experiment)

Off, unless it's turned on in [Settings](settings.md), under Experiments. Then:

- **The tabs are under the bar on Windows too**, over the console they're of: the bar is
  the title bar, with the sidebar's button first. "Always show tab bar" says whether one
  tab alone has that row.
- **The sessions button's list is the sidebar** (`sidebar.js`): the same list, of the host's
  sessions that *aren't in this window*, from the same button. It slides out from the side
  and pushes the console over, and the button, which stays where it is, folds it again. In
  a window too narrow for both, it folds by itself, and slides out *over* the console, till
  a click elsewhere. A click on a row, or a drag, brings a session in, and a tab dragged to
  a place among the rows is detached, and stays there. Rows never reorder themselves, so
  they are where the user last saw them. A dot is on one that needs the user, and on the
  button when it's folded.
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

**What slides, slides in one piece**, and the console is laid out once: at the end as the
sidebar comes out, or before it folds. A console tells its program each size it has, and a
full-screen program would draw itself again for each.

**What's beside a tab is a tab**, in the other half, and not in a panel: a command's output
(right-click it), the shell's variables, a file. Such a tab (`view-tab.js`) is another
tab's: it goes with that one, isn't in the sidebar, and isn't there after a reload; and
closing it closes only it. The output is a copy that gets the same updates (`OutputView.copy`),
and loads the lines it shows from the server, as the console does.

**What's dragged is asked for once** (`drops.js`): a tab from a strip and a row from the
sidebar go to the same places, each of which shows that it would take it. A tab over the
middle of the window, or out of it, gets a window of its own, as without this.

A tab that's shown but whose half hasn't the focus is of the class `aside`: like those
`behind`, its console leaves the window's keys alone.

Not done:

- An agent's tab can't be put aside: it ends with its tab.
- A program that fills the screen shows only in the console, not in its output's tab.
- Find looks only in consoles, not in what's beside them.
- The order of the rows is the window's own, till it's closed.
