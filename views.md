# Views of a session, as tabs

A console's tab *is* its session. A view only looks into one: a command's output, a
program's full screen, the shell's variables. Any of them could have a tab, named for
the session it's of ("Variables: proj"). Nothing of this is built.

- **× on a view closes only the view**, never the shell or the program.
- **A view goes when its session does**, ended or detached.
- **Views aren't in the sessions list, or the [sidebar](sidebar.md)**: there's nothing in
  them to put aside.

| View | What for | What to settle |
| --- | --- | --- |
| A command's output | To keep a log or a test run in sight, still growing, while going on in the console | The least. The one to try first: it needs no side by side |
| A program's full screen | To read what's above while `vim` or `top` runs, which takes the view now | The command's cell says where the program went; × puts it back; the tab goes as the program ends. The shell is still busy, and the prompt has to say so. Its size is its tab's |
| Variables | Beside the console, mostly | Little gained before there are two halves |

A file isn't a view of a session: it's the host's, and a window has one host. It can
outlive the shell that named it.

**The side panel** might go, once there are [two halves](sidebar.md#side-by-side): it would
be a view in the other one. Till then it stays as it is. One panel for the window, which
follows the console with the focus, was passed over: with two consoles in sight it would
change at each click.

**In another window**, a view would attach to the session itself, as a moved tab does. For
what's only read, that's harmless. A full-screen program takes its size from the window
last typed in, so there it would need a rule: the one that shows it says.

**What a page alone knows is lost** as a tab moves to another window: a half-typed
command, the panel, folded cells, where it was scrolled to. What should be kept goes to the
session, which gives it back on attaching, after a reload too, and not from page to page.
Where a view is scrolled to is the viewer's, and stays out of it.
