The app's window
================

Status: new. The window of `console` and `console.exe`: tabs, a bar about the
one in front, and a side panel. A browser's tab (`console web`) keeps the
plain page, with a status bar: the browser has tabs and an address bar of its
own.

What's there
------------

- **Tabs** (`tab-strip.js`, `tab.js`). Each is a console, with a session of
  its own, on any host. The label is the folder, and what has run there for
  a while; the icon says a command is running, wants an answer, or in a tab
  behind, has ended or failed. They're dragged to reorder them, onto another
  window's tabs, or out into a window of their own. One that's closed can be
  reopened, shell and all, while its session waits (a minute).
- **The bar** (`nav.js`): back, forward and home, and an address: the host,
  the folder, and the shell's state worth showing (the branch). Typing a
  folder goes there without running a command; `host:folder` opens a tab on
  that host. From its chevron, or the machine's icon, or as one types, it
  offers all there is to go to: folders, the machine's other sessions, and
  hosts. Ctrl-Shift-P has the sessions and hosts too, after the window's
  actions (see Actions). What was in the status bar is here, but for notes
  ("Copied"), which show for a moment over the bottom of the window
  (`toast.js`), and the shell's name, on the tab, pointed at.
- **The panel** (`panel.js`), of a tab's own, for things to look at with its
  console: files that links name, if the server can't open them on the user's
  desktop (`file-panel.js`); and the shell's variables, those set since it
  started and the environment, with what the last command changed marked
  (`variables.js`). Each has a tab in it, once there are two. It docks right,
  left or at the bottom, dragged there by its header or sent by its menu. Its
  edge sizes it; pulled in past half its least size, it closes; double-clicked,
  it's as it was. In a window with no room for both, it's over the console.
  Where it is, and its size there, hold for the next.

`app-window.js` joins them. A console itself knows nothing of tabs: those not
in front are `inert`, and leave the page's keys alone
(`ConsoleElement.behind`). They keep their size, so their programs go on
drawing as they were.

Going to a folder, back and forward are requests to the shell between
commands (`dir`, in the protocol), not commands: they aren't in its history.
While a command runs, they wait for the user to ask again.

Looking native
--------------

Each platform has its own arrangement, not only its own colors:

| | Windows 11 | GNOME | Mac |
| --- | --- | --- | --- |
| Title bar | the tabs | the bar | the bar |
| Tabs | in the title bar | under the bar, once there are two | under the bar, once there are two |
| Its buttons | the page's, as tall as the bar | the page's, those the user has, at the side they have them | the system's |
| Behind it | Mica Alt | the window's color | the window's color |
| Icons | Segoe Fluent Icons, Windows' own font | Adwaita's symbolic icons, in the page | drawn like SF Symbols, which can't be shipped |
| Font | Segoe UI Variable | the one the user chose (`font: menu`) | San Francisco |
| Menus | New tab, Ctrl+T | New Tab, Ctrl+T, with an arrow to the button | New Tab, ⌘T, and the menu bar |
| Values from | WinUI's `generic.xaml` | libadwaita's stylesheet | the Human Interface Guidelines, and AppKit's named colors |

It's in layers, so a platform can be changed without the others:

- `static/window.css` lays the parts out, for any platform. How they look is
  variables at its top, whose defaults are the console's own colors.
- `static/platform/windows.css`, `gnome.css` and `mac.css` each set those, and
  have what only that one does, all under a class of the page's root. A value
  has the name the platform has for it beside it, to look up when it changes.
- `src/platform.js` has what a style sheet can't say: whether the tabs are on
  top, how menus are worded, and the icons (`src/platform/*-icons.js`).

The page picks by the system its browser is on; Linux's desktops all get
GNOME's. `&platform=mac` (or `windows`, `gnome`) at the end of a page's address
shows another, to work on it.

The windows
-----------

`nativeWindow` (`cmd/console/app/native.go`) opens windows of the app's own
through Wails, with a file for what differs: `native_windows.go`,
`native_linux.go`, `native_darwin.go`. Windows builds always have it. Linux and
Mac ones do with `-tags purego`, which finds GTK and WebKit, or AppKit, as it
runs, with no C compiler; without the tag, or without WebKitGTK 6.0 there, the
window is a browser's.

The page draws the title bar in all three, and asks for the rest by message
(`window.js`, `title-bar.js`):

- Windows: a window with no frame, but its shadow and corners. The page says
  what moves it (`app-region: drag`), and has strips along its edges to size it.
  Behind the tabs the page is transparent, over Mica Alt, from Windows 11 22H2;
  before, it's the color Windows falls back to.
- Linux: as an AdwWindow, a window with a title bar GTK has but doesn't show,
  so its shadow, corners and edges are GTK's. (Wails' frameless window is a bare
  rectangle.) WebKit has no `app-region`: the page says when it's dragged.
- Mac: the system's title bar, transparent, with the page under it. The menu
  bar has what the window's menu does, and Edit, without which a Mac's app
  can't copy or paste.

A browser's app window has the browser's title bar, and the strip of tabs once
there are two.

What they don't have:

- On Windows, the layouts offered when the maximize button is pointed at. That
  takes WebView2's other way of hosting (`WebView2CompositionHosting`),
  which Wails calls experimental. Win-Z shows them.
- On Windows, zooming out past 100% by key: Wails doesn't, in a window with no
  frame.
- On Wayland, tabs dropped onto another window: a program can't know where its
  windows are. They open a window of their own.
- Menus that reach outside the window: they're the page's.

How sure this is: GNOME's was compared with a libadwaita app side by side, and
driven, on X11. Windows' is by WinUI's values, in Chromium, compared with the
pictures in Microsoft's documentation that are at 100%. The Mac's has
only been built, and looked at in Chromium.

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

Actions
-------

What the UI can be told to do is an action (a command is a shell's), all of
them in one table, `web/src/actions.js`: what each is called, and which
menus have it. Its key is in `keymap.js`, by the same name. How it's done is
the window's: `app-window.js`, or `page.js`, in a browser's tab, gives each
it has a function, and says if it can be done now. An action is done to a
tab: the one in front, or the one whose menu it's chosen from.

The window's menu, a tab's, and the command palette (Ctrl-Shift-P) are made
of these, so an action has one name, one key and one test of whether it can
be done, wherever it's found. A Mac's menu bar is there before any page, so
it's from a file made of the table (`npm run keymap`). The VS Code
extension's commands are apart: VS Code wants them in `package.json`, and
most are its own.

It's ours, not a library's, as it's small: there are no plugins to add to
it, no arguments, and which key goes to what is the keymap's contexts to
say. If one of those changes, look again.

In the app's own windows on Linux and a Mac, menus are the system's: they're
its look with nothing to copy, and can reach past the window's edge. The
page sends the app the items and where (`menu:`), and is told which was
chosen, and when it closes (`platformPopup`). On a Mac it's Wails' NSMenu;
on Linux, GTK's own GtkPopoverMenu, as Wails' takes the keys it shows from
the page, from then on, so Ctrl-W would no longer reach vim.

Elsewhere the page draws them (`menu.js`), as the platform has them. A
browser has none to offer. On Windows, Wails' are Win32's, not WinUI's.
WebView2 has modern ones that an app can add to, but they open only for a
right-click, not for a button, and Wails gives no way to them.
