# Icons for programs

Tabs and the sidebar have a place for an icon, and hardly use it: it's a terminal, or
the ring while a command runs. It could say which program is there instead, as Rex's
tabs do.

![Tabs and the sidebar as they are, and with programs' icons in one color and in their own](images/program-icons.png)

Drawn by `mock-icons.mjs`, with logos from [Simple Icons](https://simpleicons.org/).

## If it's built

- **The sidebar first.** What's in it was left running, so telling the rows apart is what
  it's for, and it always has room.
- **In the text's color,** not their own. Color says what needs the user: Claude's orange is
  beside the orange of what waits for an answer, and Postgres' blue is hard to see in
  the dark.
- **A small set,** ten or fifteen of what's left open: agents, editors, REPLs, databases, ssh,
  docker. Anything else has the terminal, or the ring.
- **Which program it is** comes from the command, the name of what runs, or the `app` that a
  program gives in its status (OSC 7501, which says that's for icons too).

## What's open

- **In tabs?** On Windows it's fine with room, but a narrow tab gives up its icon for its
  name. GNOME's would cut names off to fit one, and a Mac's has an icon only to say something.
- **With the ring.** Around the icon, as drawn, it leaves 11 pixels: enough for Claude's, and
  not for Docker's or Node's. A whole icon with a small mark for "running" may be better.
- **The logos.** They're trademarks, some with rules for their use, and someone has to keep
  the list.
- How Rex picks its own isn't in its docs.
