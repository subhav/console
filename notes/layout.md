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
- **The window can have two panes**, each with a strip of tabs: a tab dragged out of its
  strip, to the left or right third of the window, makes one there. The address bar is of
  the pane with the focus. A pane goes with its last tab.

Two is as many as there are. More would need a tree of splits, and a way to size and
rearrange those; two are a list. Which tabs a pane has, and which of them it shows, is said
only by it (`pane.js`; in a window it has its strip too), and the rest is worked out from
that: a window that isn't split is a list of one, and goes the same ways.
If more are ever wanted, Lumino's dock panel is the thing to look at again: it was tried,
and ours kept for how its tabs feel, and for being the same strip with one pane or two.

**Nothing's moved in the page** as a tab goes from pane to pane: all tabs' pages are in
`<main>`, and the style sheets place them by their class (`second`). So a console keeps
where it's scrolled to, and turning this off is only another set of rules.

**What slides, slides in one piece**, and the console is laid out once: at the end as the
sidebar comes out, or before it folds. A console tells its program each size it has, and a
full-screen program would draw itself again for each.

**What's beside a tab is a tab**, in the other pane, and not in a panel: a command's output
(right-click it), the shell's variables, a file. Such a tab (`view-tab.js`) is another
tab's: it goes with that one, isn't in the sidebar, and isn't there after a reload; and
closing it closes only it. The output is a copy that gets the same updates (`OutputView.copy`),
and loads the lines it shows from the server, as the console does.

**What's dragged is asked for once** (`drops.js`): a tab from a strip and a row from the
sidebar go to the same places, each of which shows that it would take it. A tab over the
middle of the window, or out of it, gets a window of its own, as without this.

**It's one thing all the way.** Over the sidebar it's a row and elsewhere a tab, and it
changes from one to the other in the hand (`piece.js`; in a strip, it's one of the strip's
own). Where it would go there's an empty place, which the others make way for. Let go, it
goes there from where it is, and so does a row that's clicked, to its tab. Let go where
nothing would take it, it goes back.

**What's beside the console looks as the platform has it**, by its own style sheets where
those can be read, and not by a mockup:

- Windows: the console is a layer on the one sheet of Mica, as a `NavigationView`'s content
  is: a corner of 8 px by the sidebar, and a line on that side and along the top (`1,1,0,0`).
  With none, no corner. A sidebar *over* the console has its right corners round. (WinUI's
  `generic.xaml`.) Two panes are square where they're divided: WinUI has nothing for that,
  but its guidance is no corners where straight edges meet. A tab in front is of the console's
  color, as that's what it's over here, and not the bar.
- GNOME: a sidebar is as tall as the window, bar and all, in its own gray, with a line and no
  corners (libadwaita's `.sidebar-pane`). In GTK 3's look the header bar is over it all.
- macOS: also as tall as the window, with a line; and from 26 it's a panel within the window's
  edges, its corners round with the window's (Apple's guidelines say that it floats, and is
  concentric; how far in, and how round, are by eye). There the line between two panes goes
  up between their tabs too, as nothing else shows where those end.

A tab that's shown but whose pane hasn't the focus is of the class `aside`: like those
`behind`, its console leaves the window's keys alone.

Not done:

- A program that fills the screen shows only in the console, not in its output's tab.
- Find looks only in consoles, not in what's beside them.
- The order of the rows is the window's own, till it's closed.
