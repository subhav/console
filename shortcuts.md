# Shortcuts instead of profiles

Most terminals have profiles, which are clunky for what should be as easy
as going to a place in a browser. Most of what a profile holds is a place:
a host, a folder, maybe a shell and a command to start with. The address has
the first two, so a shortcut is an address saved with a name, like a
bookmark.

![Shortcuts, on Windows and GNOME](images/shortcuts.png)

1. **Saving one.** A star in the address, as in a browser. It's saved at
   once, named for its folder; the box is only to change it.
2. **In the address's list,** above recent folders. Each says what it does
   if that's more than going there.
3. **Typing its name** in the address finds it. So does the palette.
4. **In the new tab button's menu,** those on this window's host.
5. **A host marked as production.** It's the host that's marked, not the
   shortcut, so it shows however you got there.

The box and the host's color are the strongest parts. The star is fine: it's
familiar. More that builds on them:

![More about saving them, and a host's box](images/shortcuts-more.png)

6. **The star, on a place not saved.** An outline.
7. **Starring a recent folder** in the address's list, without going there.
   The star is where the list says what a choice does, so that would have to
   move, or show only on the row that's selected.
8. **Saving a command that was run.** A star beside its copy button fills in
   the whole box: its folder, and itself as what to run first.
9. **A host's own box,** like a shortcut's, only for its color.

## What choosing one does

It follows from what's in it, so it's always the same:

- only a folder on this host: this shell goes there, as a recent folder does;
- a shell or a command too: a new tab, as this shell can't become another;
- another host: a new window, as a window has one host.

From the new tab button it's always a new tab.

## Pinned in the sidebar

A shortcut could have its place at the top of the [sidebar](sidebar.md), there whether or not
it's open: the one part of it that isn't about what's running.

- **A folder** is a shortcut as above. Choosing it goes to a session that's there, or starts
  one: which of the two, if there are both, is to be decided.
- **An agent's conversation** can be pinned too, since the agent keeps it and it can be gone
  back to.
- **A shell's session** can't be in the same way: once it has ended there's nothing to go
  back to but its folder. Pinning one would pin the folder.
- With a session both pinned and in a tab, it's in two places, which the sidebar otherwise
  avoids. A pin is a way to get there, and not the session, so it may be fine.

## Open questions

- Where are they kept? With the app, so that they're there before a host is
  connected to. A file that can be edited and copied to another machine
  would do for the start.
- Colors and fonts stay out of them, as settings.
