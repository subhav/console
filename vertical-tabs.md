# Unified vertical tabs

One list down the side of the window, of everything on its host: shells and agents,
whether this window has them open or not. It's mocked up, by `mock-vertical-tabs.mjs`,
and nothing of it is built.

![On each platform](images/vertical-tabs.jpg)

## Why

- The sessions button's list is hard to take in with many sessions, and it has to be
  opened to be seen.
- An overview of agents inside a tab is in the wrong place: it's about all the tabs, but
  belongs to one. A list beside them isn't inside any.
- Agents need no list of their own. Finding one that waits for an answer, or a build
  that failed, is the same as finding a shell.

## The list

- **This window's tabs** come first, and then **"Not in this window"**: every other
  session on the host. Clicking one of those opens it in a tab here.
- **The strip of tabs stays**, and the list is a choice. The first part is exactly what
  the strip shows, so with the list folded away it's the strip, and the rest is behind
  the sessions button, which lists this window's own tabs too now. A narrow window
  always has the strip.
- **A row** has an icon with its state, a name, and how long it's been so. A second line
  is there only if it says something: what it asks, "Your turn", a command's folder, or
  how it failed. An idle shell is one dim line.
- Nothing in it moves by itself. A dot says what needs one.

![The strip, and the rest behind the button](images/vertical-tabs-strip.jpg)

## Closing and detaching

- **A tab's × ends its session**, as now: a minute later, so that it can be reopened.
- **"Detach" becomes "Remove from window"**, in the tab's menu: the row goes to the
  second part. It's for tidying up, not a state to know about.
- **The same session in two windows** is allowed, because preventing it takes more: a
  click always shows the session here, rather than switching to a window that has it.
  A full-screen program has the size of the window last typed in, as now.

**Not decided: what closing a window does.** It ends its sessions now, unless they're
detached first.

- If it only closed the window, "Detach window" could go, and nothing would be lost by
  accident. But idle shells would be left behind, which one mostly wants gone. An × on
  each row of the second part would make that easy to clear.
- If it goes on ending them, detaching stays as it is, with a better list.
- Ending only the idle ones was passed over: what closing does would depend on what
  happened to be running. So was a rule that differs between the list and the strip.

## Each platform

- **Windows:** the list and the bar lie on Mica, and the console is a sheet on it with
  one rounded corner. The strip would go under the bar, instead of at the top of the
  window, so that nothing in the bar moves as the list folds. It's still WinUI's strip,
  which may have a row of its own. With no list, tabs at the top are what Windows' own
  apps have.
- **GNOME and macOS:** the strip is under the bar already. macOS 26's list is a panel of
  glass, drawn here from memory.

![Windows, with tabs under the bar](images/vertical-tabs-windows-strip.jpg)

The list can turn into the strip, in about half a second, each row becoming its tab:
[Windows](images/vertical-tabs-windows.mp4), [GNOME](images/vertical-tabs-gnome.mp4),
[macOS](images/vertical-tabs-mac.mp4). They're from before the list had two parts. The
second part would only fade. As a window is narrowed, it may be too much.

## What it needs first

- **Agents that outlive their tabs.** One ends with its tab now, so it can't be in the
  second part, or in two windows.
- **More from the host about each session.** It gives a session's shell, folder and
  command, but not since when, or how the last command ended. Agents would have to say
  what they're doing.
- **Being told of changes.** The list is fetched when it's opened now. One that's always
  in sight has to keep up.

## Passed over

- **Everything in one list, undivided.** It's simplest, but a strip can't show it: with
  eleven sessions, either the names are cut to a few letters, or some have to be hidden
  by a rule that nobody can see, such as which were used last.
- **"Also running here"** as the second part's name. A shell at its prompt isn't running
  anything, and it doesn't say what sets them apart.
- **The list in place of the strip.** The strip would be missed.
- **WinUI's items with an accent line**, as the strip under the bar. They're meant for a
  few fixed places in an app, not for what's opened, closed and moved.
