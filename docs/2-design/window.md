The app's window
================

Status: new. The window of `console` and `console.exe`: tabs, a bar about the
one in front, and a side panel. A browser's tab (`console web`) keeps the
plain page, with a status bar: the browser has tabs and an address bar of its
own.

What's there
------------

- **Tabs** (`tab-strip.js`, `tab.js`). Each is a console, with a session of
  its own, on any host. The label is the folder, and what has run there for a
  while; the icon says a command is running, wants an answer, or in a tab
  behind, has ended or failed. They're dragged to reorder them, and out of the
  strip into a window. One that's closed can be reopened, shell and all, while
  its session waits (a minute).
- **The bar** (`nav.js`): back, forward and home, and an address: the host,
  the folder, and the shell's state worth showing (the branch). Typing a
  folder goes there without running a command; `host:folder` opens a tab on
  that host. What was in the status bar is here, but for notes ("Copied"),
  which show for a moment over the bottom of the window (`toast.js`), and the
  shell's name, on the tab, pointed at.
- **The panel** (`panel.js`), beside a tab's console and going with it: a file
  a link names, if the server can't open it on the user's desktop
  (`file-panel.js`); or the shell's variables, those set since it started and
  the environment, with what the last command changed marked
  (`variables.js`).

`app-window.js` joins them. A console itself knows nothing of tabs: those not
in front are `inert`, and leave the page's keys alone
(`ConsoleElement.behind`). They keep their size, so their programs go on
drawing as they were.

Going to a folder, back and forward are requests to the shell between
commands (`dir`, in the protocol), not commands: they aren't in its history.
While a command runs, they wait for the user to ask again.

The title bar
-------------

`console.exe`'s window has no frame: the tabs are in its title bar, which the
page draws, with Windows' buttons. What's native still: its shadow and
corners, moving it (`app-region: drag`, which WebView2 gives the window),
double-clicking, and the system menu. The page asks for the rest by message
(`window.js`): the buttons, and sizing it by strips along its edges, as a
window with no frame has none. A browser's app window has the browser's title
bar, so its strip of tabs shows only once there are two.

It looks as Windows 11 does (WinUI's TabView, menus and text boxes), with its
values for text, fills and lines, from `window.css`. What it doesn't have:

- The layouts Windows 11 offers when the maximize button is pointed at. That
  takes WebView2's other way of hosting (`WebView2CompositionHosting`),
  which Wails calls experimental. Win-Z shows them.
- Mica: the title bar is a color like it, not the desktop's showing through.
- Zooming out past 100% by key: Wails doesn't, in a window with no frame.
- Tabs dragged from one window into another. The picker (Ctrl-Shift-P) goes to
  a session another window has.

Why not a framework
-------------------

Lumino, Golden Layout and Dockview give docking: panels split and dragged
anywhere. This has a strip of tabs and one panel, a few hundred lines, most of
them about looking and acting as the platform's do, which would be ours to
write over any of them. If consoles come to be split side by side, look
again.

Left out, for later
-------------------

- Consoles side by side, and a command's cell, or a program's full screen, in a
  tab of its own.
- A tree of files. The address offers folders as it's typed.
- Jobs: the console doesn't handle them enough yet to list them.
- Finding in a file shown in the panel.
