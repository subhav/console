# Shortcuts instead of profiles

Built on `claude/experiments`, all but pinning in the sidebar. A command is saved from its
right-click menu, not by a star.

Most terminals have profiles, which are clunky for what should be as easy
as going to a place in a browser. Most of what a profile holds is a place:
a host, a folder, maybe a shell and a command to start with. The address has
the first two, so a shortcut is an address saved with a name, like a
bookmark.

![Shortcuts, on Windows in the light and GNOME in the dark](images/shortcuts.png)

1. **Saving one.** A star in the address, as in a browser. It's saved at
   once, named for its folder; the box is only to change it. On a place not
   saved, it's an outline.
2. **With the folder selected** (Alt-D), the list has the shortcuts on this host,
   above recent folders, which are built. Each says what it does if that's more
   than going there. A folder that's both is there once, as the shortcut. The
   row that's selected has a star, to save a recent folder without going there.
3. **With all of it selected** (Alt-D again), it has those on every host, and
   then the hosts.
4. **Typing** finds a shortcut by its name, on any host, before anything but a
   folder of just that name here. So does the palette.
5. **The new tab button's menu** has those on this window's host.
6. **A host's color,** such as red for production. It's the host that's marked,
   not the shortcut, so it shows however you got there, and in the lists before you
   do. It's in a box of the host's own.

And from the first round of these: a star beside a command's copy button fills in
the whole box, its folder, and itself as what to run first:

![Saving a command that was run](images/shortcuts-more.png)

## What choosing one does

It follows from what's in it, so it's always the same:

- only a folder on this host: this shell goes there, as a recent folder does;
- a shell or a command too: a new tab, as this shell can't become another;
- another host: a new window, as a window has one host.

From the new tab button it's always a new tab.

## The default, as a shortcut

Mocked up, not decided. Where new windows open is a host, and perhaps a shell, a folder and a
command: a shortcut without a name. So it's one choice, from the shells here, the other hosts,
and the shortcuts:

![Where new windows open, in Settings and in a shortcut's box](images/default.png)

- **It's a copy** of the shortcut, as PowerShell or Debian in that list isn't one. Changing the
  shortcut that's the default changes both.
- **The preferred shell stays apart**, as it's for every host that has it: fish on all that do,
  whatever the default is. A default that names no shell, such as Debian, gets it.
- **The new tab button's menu** opens the others once. What's on another host says that it's a
  window, as a window has one host.

![The new tab button's menu](images/default-menu.png)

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

## What's open

- Colors and fonts stay out of them, as settings.
- GNOME's menu for the app in the dock could have them, by `console -shortcut`, as
  Windows' taskbar does.
