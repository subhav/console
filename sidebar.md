# A sidebar for sessions

Tabs are what one is working on, and the sidebar is what one has put aside: the host's
other sessions, shells and agents alike. It's built, as an experiment, on `claude/experiments`,
with the tabs side by side: see `notes/layout.md` there. What's here is what led to it.

[A video of it](images/sidebar-built.mp4), filmed from the app's page by `film-sidebar.mjs`.

![The sidebar, and two tab bars](images/sidebar.jpg)

[A video](images/sidebar.mp4) of sessions going in and out of it, by `mock-sidebar.mjs`.

## Why

- The sessions button's list is hard to take in with many sessions, and it has to be
  opened to be seen.
- An overview of agents inside a tab is in the wrong place: it's about all the tabs, but
  belongs to one. A sidebar isn't inside any.
- Agents need no list of their own. Finding one that waits for an answer, or a build
  that failed, is the same as finding a shell.

## What it is

- **A session is in one place**: in this window's tabs, or in the sidebar, under "Not in
  this window". It's the sessions button's list, kept open, but without this window's
  own tabs. It's closed unless one wants it, and the button still has the list.
- **A session goes where it's dropped**, and turns into a row or a tab on the way.
  Clicking a row brings it into the tabs too, those last used if there are two bars.
- **A row** has an icon with its state, a name, and how long it's been so. A second line
  is there only if it says something: what it asks, "Your turn", a command's folder, or
  how it failed. An idle shell is one dim line.
- **Nothing moves by itself.** One mostly goes straight to a session, by where it is, so
  a row that needs one gets a dot, and stays where it was. With the sidebar closed, the
  dot is on the button.

## Opening and closing it

The sessions button's list *is* the sidebar. There's no menu besides.

- **The button slides it out, and pushes the console over**, and folds it again. It stays
  where it is, so that it can be clicked twice, and what opens a tab moves beside it.
- **It folds by itself** as the window gets too narrow for both (820px), and comes back
  as there's room.
- **In a narrow window it slides out over the console**, from the same place, and goes at a
  click elsewhere.
- **The dot is on the button once it's folded.**
- It takes about a quarter of a second, fast and then settling. A program that fills the
  screen is told its new size once, at the end.

## One tab, and no sidebar

This is the common case, and it has to stay as plain as it is. GNOME and macOS have no
tab bar then, already. With the bar on top, Windows needs none either, and so has a row
less than now.

![One tab, on each platform](images/sidebar-one-tab.jpg)

What that costs on Windows: the tabs aren't at the very top, as its own apps have them,
nor at the screen's edge in a maximized window; the shell's name has no place with one
tab; and the console moves down as a second is opened. The strip under the bar is still
WinUI's, which may have a row of its own.

## Side by side

Dropping a session on the right half makes a second tab bar there, and taking the last
tab out of it closes it. There's no button or mode for it. Two at most.

![Two tab bars on GNOME and macOS](images/sidebar-two-bars.jpg)

- **The address bar** is above both, and is about the half with the focus.
- **Which half has the focus:** the other's tabs are dimmed, as an unfocused window's are
  now. That's from the app itself, in the picture above; the video doesn't have it.
- On macOS 26 each half's tabs have a track of their own, so they're plainly two. Before
  it, tabs fill the width, and two bars would look like one but for a gap.
- With one tab in each half, both still need their bar, to say what they are.
- Half of a small window is tight, more so with the sidebar open.
- [Lumino](lumino.md)'s dock panel could do this, and a whole grid for the same code.

## Closing and detaching

- **A tab's × ends its session**, as now: a minute later, so that it can be reopened.
- **Detaching is putting a tab in the sidebar**, or "Remove from window" in its menu,
  which one needs when the sidebar is closed, or there's no tab bar.
- **The same session in two windows** is allowed, because preventing it takes more: a
  click always shows the session here, rather than switching to a window that has it.
  A full-screen program has the size of the window last typed in, as now.

## Not decided

**What closing a window does.** It ends its sessions now, unless they're detached first.

- If it only closed the window, "Detach window" could go, and nothing would be lost by
  accident. But idle shells would be left behind, which one mostly wants gone. An × on
  each of the sidebar's rows would make that easy to clear.
- If it goes on ending them, detaching stays as it is, with a better list.
- Ending only the idle ones was passed over: what closing does would depend on what
  happened to be running.
- **With one tab there's no tab bar, so only the window's × is in sight.** If closing a
  window and closing a tab mean different things, only one of them can be done there, but
  by a key, a menu, or `exit`. If they mean the same, it's detaching that has nothing in
  sight: there's no tab to drag to the sidebar. Keeping the bar for one tab would show
  both, but takes the row that having none saves. It's not clear which is right.

**The order of the rows**, once they can be dragged: whether it's each window's or the
host's, and who keeps it.

**Dropping a tab with the sidebar closed.** The sessions button could open it as one
drags over it.

## What it needs first

- **Agents that outlive their tabs.** One ends with its tab now, so it can't be put aside,
  or be in two windows.
- **More from the host about each session.** It gives a session's shell, folder and
  command, but not since when, or how the last command ended. Agents would have to say
  what they're doing.
- **Being told of changes.** The list is fetched when it's opened now. One that's always
  in sight has to keep up.

The tabs under the bar on Windows, and side by side, need none of these.

## Passed over

- **Unified vertical tabs:** a list of everything, this window's tabs first, that turns
  into the strip when it's folded. Its open tabs are in two places, or in one that
  changes, and with two tab bars it would have to say which each is in. What it has over
  this is that rows say more than tabs do. Its videos, and what was thought of for each
  platform, are in this branch's history, at 6a610db.
- **Everything in one list, undivided.** A strip can't show it: with eleven sessions,
  either the names are cut to a few letters, or some are hidden by a rule nobody can see.
- **Tabs that the next click replaces**, for looking into several sessions. One mostly
  goes straight to one.
- **"Also running here"** as the name. A shell at its prompt isn't running anything, and
  it doesn't say what sets them apart.
- **WinUI's items with an accent line**, as the strip under the bar. They're meant for a
  few fixed places in an app, not for what's opened, closed and moved.

![Unified vertical tabs](images/vertical-tabs.jpg)
