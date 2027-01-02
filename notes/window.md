The app's window
================

Status: in use. The window of `console` and `console.exe`: tabs, a bar about the
one in front, and a side panel. A browser's tab (`console web`) has less of
the same: see [In a browser's tab](#in-a-browsers-tab).

What's there
------------

- **Tabs** (`tab-strip.js`, in `tabbar.js`; `tab.js`). Each is a console, with a session of
  its own (`console-tab.js`), or a conversation with a coding agent
  (`agent-tab.js`; see [agent.md](agent.md)), all on the window's host (see One
  host for a window). `Tab` is what the bars ask of either. A console's label is the
  folder and the shell, or instead the command that has run there for a while, and the window's title is
  the front tab's, then the host if it's another; the icon says a command is running, wants an answer, or in a tab
  behind, has ended or failed. They're dragged to reorder them, onto another
  window's tabs, or out into a window of their own; or onto the sessions
  button, to detach. Out of the strip, the tab goes with the pointer. The page
  draws it as far as the window's edge. Past it, the app shows a picture of it,
  which the page makes as the drag starts (`tab-picture.js`).
  On Windows that's in a small window that isn't a web view, which would take 22 MB
  (`picture_windows.go`), and both are there for a few frames as one takes over from
  the other. On Linux, GTK drags the tab as soon as it's out of the strip and has come to the pointer, with the
  picture as its icon (`drag_linux.go`), as libadwaita does: on Wayland, only the
  desktop knows which window it's over. The page is told where the pointer is
  from then on, as it no longer has it, and does the rest as elsewhere. On a Mac, or on X11
  with no compositor, it isn't seen past the edge. Meanwhile the others close up, and part
  again as it's back. One that's opened grows into its place, and one that's closed shrinks
  away, as in libadwaita (`tab-motion.js`); closed by the pointer, the rest keep
  their width till that leaves them. A narrow one keeps its name: its icon goes, unless it says
  something, and its close button, but for the one in front. Past that, the strip scrolls, and
  fades where there are more. Another window shows one that's over its tabs as if it were one
  of them, where it would be once dropped (`offer`; the app says which window: `carried` in `native.go`). One that's closed can be
  reopened, shell and all, while its session waits (a minute).
- **Sessions**: a button first in the title bar, always there, with how many of
  the host's sessions are detached beside it, if any are. It lists the others
  there (`places.js`), those left running first, from the last one left, each as its tab would be: by its
  command, with the folder under it, or, dimmed, the folder it's idle in, in full
  only if another's is called the same. One that needs the user, or has
  ended what it was doing since it was left, has a dot, and so does the button
  ([activity.md](activity.md)). It says how long it has been so, or was detached, or
  that it's in another window, which choosing it goes to. This window's own are its
  tabs; the palette has those too, and says what choosing each does.
- **The bar** (`navbar.js`): an address, with the host, the folder, and the
  shell's state worth showing (the branch): see The address; then a button for
  the host's ports that are forwarded, while there are any, one to find text,
  and the window's menu. It has no back, forward or home: going to a
  folder changes where commands run, and not just what's seen, so they're not
  what those are elsewhere. Back and forward are in the menu, as the previous
  and next folder. Ctrl-Shift-P has the sessions and hosts too, after the window's
  actions (see Actions). What was in the status bar is here, but for notes
  ("Copied"), which show for a moment over the bottom of the window
  (`toast.js`), and the shell's name, on the tab, pointed at.
- **The panel** (`panel.js`), of a tab's own, for things to look at with its
  console: files that links name, if the server can't open them on the user's
  desktop (`file-panel.js`); and the shell's variables, those set since it
  started and the environment, with what the last command changed marked
  (`variables.js`); and a conversation with a coding agent ([agent.md](agent.md)).
  Each has a tab in it, once there are two. It docks right,
  left or at the bottom, dragged there by its header or sent by its menu. Its
  edge sizes it; pulled in past half its least size, it closes; double-clicked,
  it's as it was. In a window with no room for both, it's over the console.
  Where it is, and its size there, hold for the next.

`app-window.js` joins them, on what it has in common with a browser's tab
(`page.js`). A console itself knows nothing of tabs: those not in front stay
laid out but aren't drawn (`content-visibility`), and leave the page's keys
alone (`ConsoleElement.behind`). They keep their size, so their programs go on
drawing as they were.

One host for a window
---------------------

A window's tabs are all on one host, so the window can say which, and a new
tab needs no asking:

- A new tab is on the same host, in the same folder.
  Its shell is the user's there. For another that the host has, there's the new
  tab button's own menu (right-click), and the palette; and the tab after it has
  the usual again.
- A new window (Ctrl-N) is where windows open: this machine (on Windows, its WSL
  distribution), or the host in the settings. It's in the same folder if the window it's
  asked in is there too.
- Only an ssh host is remote. Another WSL distribution's name is in the address, to tell
  it from the usual one, but there's no ring while its shell starts.
- Going to another host opens a window, always. A tab dropped on a window of
  another host's opens one too.
- Attaching to a session opens a tab, or goes to the one that has it. The tab
  it's asked in stays as it is, used or not. The one time a tab is used again
  is to go back to its own session: Reattach, in a browser's.

A host is known by what the app calls it, `to` in a page's place
(`sameHost`, in `app.js`): the name the user goes to it by. By two names, it's
two hosts. A WSL distribution and a `Host` in `~/.ssh/config` may have the same: each is
listed, with how it's reached. What's kept by name (shortcuts, recent folders, a color) is
the distribution's, so give the other a name of its own.

Keyboard shortcuts
------------------

Ctrl-Shift-? shows the keys most worth knowing on one sheet (`cheat-sheet.js`), and
closes it again; it's in the menu too. That's GNOME's key for it, and works even while a program
is reading keys. Plain Ctrl-/, which some apps have for this, comments a line out at the
prompt, as in any editor. What the sheet lists, and calls each, in
a few words, is with the keys, in `app-keymap.js`.

About it
--------

About Raggedy Console, last in the menu and the palette, is the one place in the window
with the logo. It says which build it is: the commit, as Go records it
(`build.go`), so there's nothing to set when building. A build of something
other than a clean commit says it's modified.

It's a dialog in the window, not a window: WinUI has it so (`ContentDialog`),
and so has GNOME since libadwaita 1.5 (`AdwAboutDialog`). It's closed as those
are: by a button at its foot on Windows, and by one as a window has on GNOME. A
Mac's app menu has the system's own, in a window, besides.

The address
-----------

The host is shown without its domain, which is in its tooltip, and in the box
once it's edited. A numeric address is shown whole.

It's edited as one, `[user@]host:folder`, from either part:

- From the folder (a click, Ctrl-Shift-L, the chevron), the folder is selected, to
  type another. Its list has shortcuts and recent folders on this host. Ctrl-Shift-L again is as
  the host's button.
- From the host's button, all of it is, as another host has other folders. Its
  list has shortcuts and recent folders on any host, a few of these, then the other hosts.

A shortcut is an address saved with a name, and perhaps a shell or a command to
start with (`shortcuts.js`): what other terminals have profiles for. The star in the address
saves the folder at once, named for it, and opens a box to change that (`boxes.js`).
Filled, it's saved already. A command's menu saves it, to run in its folder. They're in the
settings, as they're the user's to edit and copy. What choosing one does
follows from what's in it (`Places.shortcutChoices`), and the list says it, if it's more than
going there:

- Only a folder on this host: this shell goes to it.
- A shell or a command too: a new tab, as this shell can't be another.
- Another host: a new window.

They're in the palette too, and those on this host in the new tab button's menu, where
one always opens a tab. `console -shortcut` opens one in a window, which is what
the menu of the app's button on Windows' taskbar does (`jumplist_windows.go`).

A host can have a color (`hostColors`), such as red for production, chosen in the box
that a right-click on its button opens. It's on its name in the address, and in the lists.

A recent folder is one a command was run in, but for a command that only went
on to another, as `cd` does. The app keeps them (`folders.json`, beside the
settings, which are the user's to edit; `folders.go`), the last first and 50 for a host, so any window
offers them, and before a host is connected to. In a repo, its top folder is
before them. One that's a shortcut isn't there twice, and the row that's selected has a
star, to make it one, and an × that takes it out of the list (so does Shift-Delete, as in a browser's), till it's used
again. One that's gone is dropped once it's chosen. With an agent in the
tab, the folders with conversations are first.

Once something's typed, the list is of what it may be: folders it may go on
to, under "Go to folder", shortcuts and recent ones whose name begins like it, then hosts,
under "Connect to". A folder that's there comes first. For a name that isn't
one, shortcuts are next, on any host, then recent ones, and for a path, the folders it may go on to. After the host's own name
(`devbox:stag`) it's a folder there, and so is what's typed from the folder, on
a machine with no name. `staging:` can only be a host, and what has a slash, or
starts with `~` or `.`, only a folder. The host's own name, by itself, opens
another window there. The first row is
selected, and is what Enter does, which waits for the shell to say what
folders there are: how fast one types changes nothing. Until something's
typed, no row is selected, and Enter goes nowhere.

Tab completes a folder as a shell does, and goes on in it: if what's typed can't be
completed further, in the one that's highlighted, as `web` is though there's a `web-old`;
or from one it's in already, on to the next row. Before anything's typed, it goes in the folder
that's shown, or the row that's selected. Shift-Tab goes out of one, to the folder it's
in; Escape is how to leave the address. An agent's tab has no shell to ask for folders, so
its host's are asked for (`/folders/find`).

Going to a folder, back and forward are requests to the shell between
commands (`dir`, in the protocol), not commands: they aren't in its history.
While a command runs, they wait for the user to ask again.

A tab may show one of several things in its folder, as an agent's does a conversation
([agent.md](agent.md#conversations)): that's after the folder, with a list of the others. A
shell's address has nothing there, but finds them the same, and a space after a folder
searches them.

In a browser's tab
------------------

One console, or conversation, with a status bar under it (`browser-tab.js`, `status.js`): the
host, the folder, the modes and the shell's state. The palette, notes and the
panel, for the variables and the agent, are the window's. The rest is the browser's:

- Its tabs are the tabs. What would open a tab or a window opens one of
  those, and so does a file that a link names.
- Its address is the folder, after the `#`: `#~/src/console`. Each folder the
  shell goes to is an entry in the browser's history, so back and forward go
  through them, as does Alt-Left on an empty line, and one can be typed there. As
  from the window's address, none of these are commands. If the shell can't go,
  as a command is running, or there's no such folder, the browser is sent back
  to where it was. The folder is all it says: which session it is, and the token,
  are the tab's own (`sessionStorage`), so a bookmark opens nothing by itself.
- It can't always close itself: a browser lets a page close its tab only if
  nothing was in it before, not even another folder. So once its shell has
  exited, or it's detached, it offers what may be next: to attach again,
  another shell, or other sessions and hosts (`left.js`).

`console web -app` shows the app's window in a browser's tab, to work on it;
so does `&app=tab` at the end of the link `console web` prints. With
`&platform=mac`, say, it looks as it does there; with `&material=glass` too, as on macOS 26.

Looking native
--------------

Each platform has its own arrangement, not only its own colors:

| | Windows 11 | GNOME | Mac |
| --- | --- | --- | --- |
| Title bar | the tabs | the bar | the bar |
| Tabs | in the title bar | under the bar, once there are two | under the bar, once there are two |
| Its buttons | the page's, as tall as the bar | the page's, those the user has, at the side they have them | the system's |
| Behind it | Mica Alt | the window's color | the window's color |
| Icons | Segoe Fluent Icons, Windows' own font | the user's icon theme's, or Adwaita's symbolic ones, in the page | SF Symbols, which the app has the system draw, as they can't be shipped; in a browser, ours, drawn like them |
| The shell's state's (a branch, a venv) | ours, 1px lines | ours, 1.5px | ours, 1.1px |
| Font | Segoe UI Variable | the one the user chose (`font: menu`) | San Francisco |
| Menus | New tab, Ctrl+T | New Tab, Ctrl+T, with an arrow to the button | New Tab, ⌘T, and the menu bar |
| Motion | WinUI's durations and curve; how its menus and flyouts move is by eye | libadwaita's, or the user's theme's | as filmed of AppKit's (`mac_test.sh`) |
| Values from | WinUI's `generic.xaml` | libadwaita's stylesheet | a window of AppKit's own, and the Human Interface Guidelines |

It's in layers, so a platform can be changed without the others:

- `static/controls.css` has what any app's window is made of: text styles, colors, buttons,
  fields, drop-downs, switches, menus, dialogs and alerts. It knows nothing of tabs or hosts.
- `static/window.css` has our window's parts, made of those: laid out and plainly drawn. With
  no other sheet than these the window works, and they're where a new platform's would start
  from. At their tops are variables, whose defaults are the console's own colors. Beside those, they're a design
  system's scale: its text styles by what they're for (`--body`, `--strong`, `--caption`,
  `--title`, `--display`), how tall a control is, how round, the ring of what has the focus,
  and how things move. A rule asks for one of these, not for a size of its own; a number
  is for what's a single part's. What the platform works out from another value is worked out
  here too (GNOME's buttons are so much of the text's color, a popover is rounder than its rows
  by its padding); WinUI's colors are a list, and written down as one.
- `static/platform/windows.css`, `gnome.css` and `mac.css` each set those, and
  have what only that one does, all under a class of the page's root, in the sections
  that `window.css` has and in their order, its controls among them: they're a section or two
  of each, so they aren't a sheet of their own there. A value
  has the name the platform has for it beside it, to look up when it changes.
  That's also which bar is on top and has the window's buttons, where a
  button's menu goes, and the icons: SVG files, used as masks so that they're in
  the text's color, or Windows' font. The page has the same parts everywhere,
  with some hidden.
- `gtk3.css` is over `gnome.css`, for a Linux desktop whose apps look as they
  did before libadwaita: outlined buttons, on a gradient. The app says which it
  is (`gtk3Look` in `cmd/console/app/desktop_linux.go`): libadwaita's look is for
  GNOME 43 and later, as its shell tells its version, and GTK 3's for any other
  desktop. GTK's own menus and window follow, as libadwaita isn't started then.
  The theme draws the parts itself. `gtk3-theme.css` has pictures of them, which
  the page stretches (`border-image`), with their sizes, text colors, and how
  they fade from one to another (one time for a part, where a theme has several). There
  are two sets, for screens at 100% and at any other scale, so neither the app
  nor the cache has to know which a window is on. The
  file is the usual theme, Adwaita (`TestDrawTheme` writes it); in a native window
  the user's is in place of it (`cmd/console/app/draw_linux.go`). As it starts, the app has GTK draw
  each part in each state, from widgets that are never shown, in under 0.1 s.
  That's GTK 4, which is there for the window: nearly all themes are for both, and
  look the same. One that's only for GTK 3, as Numix, is Adwaita here, as it is
  in GTK 4's own apps. (GTK 3 itself can't be in one process with GTK 4: having
  it draw took a run of its own, and a cache to do without that at each launch.)
  Chromium draws its title bar and window buttons so too, by GTK into pictures
  it stretches (`ui/gtk/window_frame_provider_gtk.cc`). So nothing here is about any one
  theme, and a page can look like one that has gradients, tabs of another shape,
  or window buttons of its own. It's drawn again as the user changes theme; another font is
  for the next launch, as WebKitGTK shows it only then. A theme
  is dark if its background is, and GTK, and so the page, is told so, as
  its name needn't say.
  To see it anywhere: `&platform=gnome&gtk3`.
- What else the user has set for their desktop is in the frame's state
  (`Frame`, in `app-protocol.d.ts`): the title bar's buttons and their side, the font for code
  (its family; the size is the console's), high contrast, and a cursor that doesn't
  blink. What a click of the title bar does is up to the app, which has GTK's
  settings for it. In a browser's window, high contrast is as the app started
  (`Launch.contrast`): Chromium doesn't ask the desktop. No animations, and larger text, reach the page by
  themselves, from WebKitGTK, which for the latter magnifies all of it.
- `src/ui/platform.js` has what a style sheet can't do, as `conventions`: a platform is a row of answers,
  such as which button of a dialog goes first, and what's drawn asks for one of those, not
  which platform it is, as with a sheet's variables. Words are one, "New tab"
  or "New Tab": `text-transform` would capitalize "to" as well, and doesn't
  reach tooltips, or menus of the system's.

The baseline is the oldest web views that the app is to work in, as of January 2027. In a browser,
it's for a current one.

| | Web view | As new as |
|---|---|---|
| macOS 15 | the system's WebKit | Safari 18.6, whichever Safari is installed |
| Ubuntu 22.04, Debian 12 | WebKitGTK 2.50, the last they get | about Safari 26.0 |
| Windows 10 and 11 | WebView2, which updates itself | Edge |

- What both WebKits have is there to use: popovers, `light-dark()`, container queries, `:has()`,
  `@starting-style`, `@property`, highlights.
- What one doesn't have may still be used if the page is as good to use without it. The ends of a row of
  tabs fade by `animation-timeline`, and on macOS 15 just end. Menus are placed with
  `anchor()`: on a Mac they're the system's, and a browser without it has them by the bar.
- Otherwise it's written for the web platform as it is, with a polyfill for what's older: one to delete
  some day, not another way for all of them. Still to be turned around so: `placeUnder`
  (`floats.js`), for `anchor()`, and the folder's width in the address, for `field-sizing`.
- To look at again as the baseline moves: `field-sizing` (Safari 26.2), `overflow-anchor` (27),
  `appearance: base-select` (27), which would take the place of code here; `closedby` (27.3), which
  only lets a click outside close a dialog too.

MDN's tables say which Safari has something. The Mac test prints what a web view there has of these, and
`CSS.supports` in one says for the others: WebKitGTK may be built without a thing.

What's the web view's, not the platform's, is in `src/app/window.js`: how the window
is moved and sized, where its buttons are if the user has moved them, and
whether the system's menus can be shown.

The page picks by the system its browser is on; Linux's desktops all get
GNOME's. `&platform=mac` (or `windows`, `gnome`) at the end of the link it's
opened by shows another, to work on it.

The windows
-----------

`native` (`cmd/console/app/native.go`) opens windows of the app's own
through Wails, with a file for what differs: `native_windows.go`,
`native_linux.go`, `native_darwin.go`. Windows builds have it. Linux and
Mac ones do with `-tags purego`, which finds GTK and WebKit, or AppKit, as it
runs, with no C compiler. The tag `nowails` leaves Wails out of any.
Without Wails, or WebKitGTK 6.0 on Linux, the window is a browser's.

The page draws the title bar in all three, and asks for the rest by message
(`window.js`, `title-bar.js`). What moves the window is for the style sheets to
say (`--grip: move`), and the page sees it dragged. That's what
`app-region: drag` is for, but WebKit hasn't it; and with it, WebView2 (Edge 159)
hung the window for up to 50 seconds at a time, as a command ran for minutes
beside another tab: its code in our process called SetWindowPos without end,
which slowed all of Windows. Our window's size wasn't changing, so it's thought to be
for a window it has over those parts of the page. It isn't known what set it
off: the parts didn't move.

- Windows: a window with no frame, but its shadow and corners. It
  has strips along its edges to size it.
  Behind the tabs the page is transparent, over Mica Alt, from Windows 11 22H2;
  before, it's the color Windows falls back to.
  Its scrollbars are Windows 11's, thin till pointed at (unless Windows
  is set to always show them), by features of Chromium's (`OverlayScrollbar`,
  and `ScaleScrollbarAnimationTiming` so they don't fade) that it may not keep.
- Linux: as an AdwWindow, a window with a title bar GTK has but doesn't show,
  so its shadow, corners and edges are GTK's. (Wails' frameless window is a bare
  rectangle.)
- Mac: the system's title bar, transparent, with the page under it. The menu
  bar has what the window's menu does, and Edit, without which a Mac's app
  can't copy or paste. The page has one of two looks to go with it: that of
  macOS 11 to 15, or Liquid Glass, 26's, at the end of `mac.css`. The system
  gives a program the windows that were usual with the SDK it says it was
  built with, which for Go is the linker's to say: 26 since Go 1.27, and 12
  before, so that a build with Go 1.26 looks as on macOS 15 anywhere. It says
  which by the version it tells the program (`hasGlass`). To choose, with Go
  1.27: `-ldflags=-macsdk=15.0`. The accent color is asked of AppKit, as WebKit
  tells pages it's blue.
  The glass on 26 is the system's own: WebKit has it for one element
  (`-apple-visual-effect: -apple-system-glass-material`), and only for a web
  view that's told to look like the system, by a method that isn't public
  (`_setUseSystemAppearance:`, in `useSystemLook`; so not for the App Store). Without
  that, or in a browser, the page draws much the same itself. The bar's buttons
  and what floats are of it, as Apple's guidelines have it. Not Wails' glass
  (`MacBackdropLiquidGlass`), which is one sheet behind the whole page; and output
  doesn't scroll under the bar, as Safari's pages do: a command pinned at the
  top would have its output come out above it.

A browser's app window has the browser's title bar, and the strip of tabs once
there are two.

What they don't have:

- On Windows, the layouts offered when the maximize button is pointed at:
  WebView2 has the mouse, so Windows can't tell what is. That's for Wails to
  solve; it does with WebView2's other way of hosting
  (`WebView2CompositionHosting`), which it calls experimental. Win-Z shows them.
- With libadwaita's look, the colors of a GTK theme. The font, the title bar's buttons, and
  light or dark are the user's, and the menus, being GTK's, are all as the theme
  has them. The bars are Adwaita's. That's as libadwaita's apps are for one
  that's only chosen in the settings, which they ignore; but colors in
  `~/.config/gtk-4.0/gtk.css`, or a theme forced with `GTK_THEME`, change the menus
  and not the bars.
- On Wayland, calling off a tab's drag with Escape while it's over none of the
  app's windows: it gets a window of its own. GTK is told the same as when it's let
  go over another app's window.
- On Windows, menus that reach outside the window: they're the page's.

How sure this is: GNOME's was compared with a libadwaita app side by side, and
driven, on X11. Windows' is by WinUI's values, in Chromium, compared with the
pictures in Microsoft's documentation that are at 100%. The Mac's was
measured beside a window of AppKit's own on macOS 26
(`cmd/console/app/testdata/appkit.swift`), light, dark and not in use, and has been
seen only in pictures of it, on GitHub's machines with 15 and 26:
`cmd/console/app/mac_test.sh`, which its Mac test workflow runs when asked to.
They have no Retina screen, so it makes a virtual one (`testdata/retina.m`),
puts bright colors behind the window and in it, for the glass to show, and turns
off Reduce Motion and Reduce Transparency, which GitHub has on. It films what
moves, and AppKit's own beside it, whose moves `mac.css` has: a list grows out of
its button as an NSPopover does, and an alert as an NSAlert. A toolbar's button
only darkens as it's pressed there, and has no other motion. AppKit's also shrink
or fade as they close; ours just go, as WebKit takes a popover off the top at
once. How the find bar comes is our own guess. The menus are the system's.

On macOS 15, where scrollbars always show (with a mouse, say), WebKit draws a
second, small thumb at the top of a list's. It does in a bare page too, whatever
the list's style.

What the window's parts are made of
-----------------------------------

As far as they can be, of plain HTML, in layers. `controls.css` has the elements themselves, styled as
little as makes them alike in every browser. A platform's sheet says how each is there: of
the element, not of where it's used. And in a window of the app's own, the app may show one
of the system's instead, as with menus (`MenuElement.system`); the page's is there without it.

- **A button** is a `<button>`. In any of the window's parts it's flat until it's pointed
  at, with nothing to ask for that; the sheets say what's different of some. Those with
  only an icon are `toolButton`s (`buttons.js`); one that's to look like a button is a `.push`,
  and what most would press of a few, `.push.usual`. Those at the foot of something are a `buttonRow`:
  in the platform's order, and on more lines if they don't fit. A button does something, and a link
  (`<a>`) goes somewhere, so there's no button that looks like a link.
- **A dialog** is a `<dialog>`, written as markup and shown by `showDialog`
  (`dialog.js`), which answers with the value of the button that closed it. One that only tells is `showInfo`, which has the rest.
- **A drop-down** is a `<select>`, and **a switch** a checkbox with `role=switch`. Where the
  browser has the system's own, it's left bare: a page that sets a control's border or
  background has it drawn as a plain box instead. That's both on a Mac, but for the switch in
  a browser other than Safari. Else `drawControls` (`controls.js`) gives it the class that the
  sheets draw, and a drop-down its list: over the box in WinUI and GTK 3, under it with a
  check in libadwaita. How a switch moves is WinUI's (`ToggleSwitch`) and GtkSwitch's.
- **What floats** is a `.float`, for its surface, shadow and material: most are a popover, which the
  browser has on top, and closes, or a dialog. How it comes is an
  animation of its platform's sheet, and how it goes, a transition to how it looks closed
  (`--leave`, for how long). WinUI's fade, and its drop-down closes back to what's chosen;
  libadwaita's dialogs spring in and shrink away, as filmed of one, while GTK's menus and
  lists come and go at once. Code never waits for it: what's chosen is done as it's clicked.
  The browser closes one for a click in the page, or Escape. For another window, a menu of
  the system's, or this window being moved, `floats.js` does, as the page then loses the keyboard.
- **A list to choose from** has one look, and one way through it with the keys, wherever it is
  (`choices.js`): in the palette, under a button, or under the address.

What makes these is in `src/ui/`, with the tab strip and the matching of keys. It's of no app in
particular: it knows nothing of hosts, sessions or settings, is told what to say, and imports only
its like (`test/layers.test.js`). `controls.css` is its sheet. What's ours is in the folders beside it, such as
`shell-icons.js` and the keymaps ([what each has](windows-and-sessions.md#in-webs-folders)).

What a browser opens for a control is the system's in some, and a page of its own in others.
As seen with `cmd/console/app/testdata/controls.html`, plain, on macOS 15 and 26 and on Linux:

| | WebKit on a Mac | WebKitGTK | Chromium on Linux |
|---|---|---|---|
| `<select>`'s list | the system's menu | its own rows | its own |
| a `<datalist>` | its own | its own rows | its own |
| a date | its own | its own | its own |
| a color | the system's | GTK's dialog | its own |
| a file | the system's dialog | GTK's dialog | GTK's dialog |
| `switch` | the system's look | a checkbox | a checkbox |

Not tried: Windows, where WebView2 is Chromium; and Chrome and Firefox on a Mac, whose
sources say a `<select>`'s list is the system's too (Firefox's from version 151).

A Mac puts a `<select>`'s list so that what's chosen is over the box's text, by the insets
that a box of the system's has. So a box that's styled has it a little off.

An element of our own is for what has state, such as the address or the panel.

Why not a framework
-------------------

Lumino, Golden Layout and Dockview give docking: panels split and dragged
anywhere. This has a strip of tabs and one panel, a few hundred lines, most of
them about looking and acting as the platform's do, which would be ours to
write over any of them. If consoles come to be split side by side, look
again.

Left out, for later
-------------------

- Consoles side by side, and a command's output, or a program's full screen, in a
  tab of its own.
- A tree of files. The address offers folders as it's typed.
- Jobs: the console doesn't handle them enough yet to list them.
- Finding in a file shown in the panel.

Actions
-------

What the UI can be told to do is an action (a command is a shell's), all of
them in one table, `web/src/app/actions.js`: what each is called, and which
menus have it. Its key is in `app-keymap.js`, or a console's in `keymap.js`, by the same name. How it's done is
the page's: `page.js` gives each that a browser's tab has too a function, and
`app-window.js` the rest, and says if it can be done now. An action is done to a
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

The browser's own context menu is only for where one types: fields, the prompt,
and a program's screen, as it can paste. The rest of what it has is for web
pages, such as Reload. A console's output has the window's menu (`app-window.js`):
Copy, for what's selected, or else what can be done with the link or the command
there. The console doesn't know of it, as in VS Code or a browser's tab it has
theirs. On a Mac, selected text has the system's, for Look Up and Services; and a
right-click there selects the word it's on.
The window's other parts have a menu of ours, or none.

A file's menu has what it can open in, each meaning one thing wherever the file
is, with what a click does first:

- "Open": its default application, as a file manager opens it. If it's a
  program, which could run, the window asks first, with its own name, as what
  printed the link chose its text (`confirmed`, in `confirm.js`). In WSL that's by extension, and
  many are scripts, such as `.py`: a click opens those in the editor, or if
  there's none, the side panel.
- "Open in VS Code", or whichever editor is the user's: at the line, if the link
  has one, which is when a click does this. The session says its name.
- "Open in side panel": what a click does where there's no desktop, over ssh.

A file on an ssh host opens in the VS Code of the user's computer, if it has it: the
app runs `code --remote ssh-remote+host --goto file` there (`vscode.go`), and VS
Code connects to the host itself. That can be slow, so a click still shows the
file in the panel. On Windows it's `Code.exe` that runs, not the `code` on the
PATH: that's a batch file, and cmd.exe would run what's after a `&` in a file's
name, which can be any program's output on the host. A page served by
`console web` isn't offered it, as its browser may be on another computer.

In the app's own windows on Linux and a Mac, menus are the system's: they're
its look with nothing to copy, and can reach past the window's edge. The
page sends the app the items and where (`menu:`), and is told which was
chosen, and when it closes (`platformPopup`). On a Mac it's Wails' NSMenu;
on Linux, GTK's own GtkPopoverMenu, as Wails' takes the keys it shows from
the page, from then on, so Ctrl-W would no longer reach vim.

Elsewhere the page draws them (`menu.js`), as the platform has them. A
browser has none to offer. On Windows, Wails' are Win32's, not WinUI's,
and look it, with a manifest or without.
WebView2 has modern ones that an app can add to, but they open only for a
right-click, not for a button, and Wails gives no way to them.
