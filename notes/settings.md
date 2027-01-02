# Settings

The app's settings are in `settings.json`, in the folder it keeps for itself:
`~/.config/raggedy-console` on Linux, `~/Library/Application Support/raggedy-console`
on a Mac, and `%AppData%\raggedy-console` on Windows. They're of the computer the
window is on, not of the hosts it goes to. They're changed in a window of their own, or by editing it.

- **`web/src/app/settings.js` is the table of them**: what each is as usual, and what it
  may be. The app reads and writes the file, and goes by a few itself (`appSettings`, in
  `app/settings.go`): those needed when there's no page yet, or none any more. A page asks
  for the settings when they may have changed, and the app looks at them then too. What one
  may be, both have to say for those few: `web/test/shared/settings.json` has examples, for
  both their tests. The server knows of none: a new session's shell, folder and limits go
  with what asks for it.
- **What's a setting:** what people reasonably want different, and no more. One that few
  would change is only in the file, with no row in the window: `colors`, `keepOutput` and
  `keepClosed`.
- **The file has only what the user has set.** One set back to the usual is taken out,
  so a better default reaches everyone else. Names it has that we don't know stay:
  they may be of another version.
- **They have a window of their own**, by Ctrl-, or the menu, called Settings on
  every platform. They're the app's, not those of the window they're asked for in; and
  the consoles are there to see as they change. The app has one, and a second Ctrl-,
  brings it to the front. (A page in a browser has one of its own, a popup.) Its frame is the
  system's, not drawn by the page as a console's is: there's nothing in it but a title.
  Left open, it keeps the app running, as any window does.
- **It's a form** (`settings-window.js`): the app's page with `?settings`, with no
  session and no connection. A setting is a row in `groups()`, a plain `<input>` or `<select>`
  that shows the setting and saves it when it's changed. It goes one way: a change is saved, the file is
  read back, and the page is styled (`settings-look.js`) and the form drawn again by what it has. What's
  changed holds at once, in every window, as in the platforms' own settings, with no OK or
  Cancel. How a row, a group and a switch look, and move, is the platforms' sheets' to say, once
  each. The groups are a
  list down the side, the same on every platform: radio buttons, of which the browser has one
  chosen, and the arrow keys. The window stays the same size whichever it is.
- **The font is chosen from the monospace ones there are**, which the app lists
  (`app/fonts.go`), as a page can't without the user's leave. The file may name any other,
  which is then in the list too. It's the console's: its commands, their output, and
  programs on the full screen.
- **Light or dark** (`appearance`) is the page's `color-scheme`, which all its colors go by
  (`light-dark()`), and the `dark` class of its root for what isn't a color. The app has the
  system draw its part the same (`platformAppearance`). A GTK 3 theme may have both, or
  another by its name with `-dark` after it. If it has neither, the page is in Adwaita, and
  the window's edge stays as the theme has it.
- **`accentTitleBar`** tints Windows' title bar with the accent color when it's solid: Mica is
  never touched. It's off, as plain gray is what Windows' apps have. Windows can't be asked whether it's
  drawing Mica, so the page goes by what stops it: transparency effects being off, which
  `prefers-reduced-transparency` tells, and energy saver, or battery saver before that, which that doesn't, so the app does
  (`energy_windows.go`). Only the window in use is tinted. With the setting off, the page leaves it all to Windows.
- **The shell and the folder** (`shell`, `folder`) are for a new session, on any host. What's
  asked for goes first, a shell from the menu, or a new tab's folder, which is that of the tab
  before; then `-shell` and `-dir`; then these. The app sees to that (`Relay.startMessage`), and asks the
  host for one session, all said. Only the host knows which shells it has: so the one that's set goes as
  the one to prefer, and if it's lacking, it's as if not set. `shell` may be a list, of which
  the host takes the first it has: so one who has fish on some hosts gets bash on the others.
  A list is only to be made in the file; the window shows it as one more choice.
- **`host`** is where windows open, by the name shortcuts have for it (`Config.openOn`).
  `-ssh` and `-wsl` go first; and a launch with a folder or a session of its own is for this
  computer, as that's what it named. Each launch looks at it, so it holds without a restart.
- **`keepSessions`** is what closing a window does with its sessions, as in VS Code's
  extension. Closing a tab ends its session whatever that says, the last tab too; and one
  that nothing was run in ends anyway.
- **`openFiles`** is what a click on a file does, where it can: a host with no desktop has no
  default app, and a script isn't opened in one, which would run it (`opening.js`).
- **A theme is a file of VS Code's**, as it is there: the most there are, by far. The
  console comes with a few (`web/static/themes`), and the user's own go in `themes`,
  beside `settings.json`, and are named by their file. There's one for the light and one
  for the dark, and which it is goes by `appearance`. `colors` goes over either, by
  the names VS Code has for them: `{"editor.background": "#1a1a1a"}`. A theme's file is read
  as the settings are, so one that's being written shows in a new window; `colors` at once.
- **`app.css` has a theme's colors as `--color-…`**, by their names in its file, with ours
  for any it lacks. VS Code's extension gives it those VS Code has for a page
  (`webview/main.js`), so there's the one mapping, which knows nothing of VS Code itself. What's in between, as
  borders, is mixed of the text's and the background's. Syntax is by a theme's rules for
  TextMate's scopes (`theme-file.js`), which VS Code gives no page: the extension has ours.
- **How far a theme goes is the platform's sheet's to say.** The console is in it everywhere.
  Around it, a window whose color is only what the rest is on takes a tint of the console's:
  GNOME's, and macOS 26's. On Windows that's the tab in front and the bar, one surface with
  the console, and the title bar stays the system's. Where the bar is drawn by the system, or
  as its, on GTK 3 and macOS before 26, it isn't. Menus, dialogs' controls and the settings'
  window aren't either.
- **The shell's status is shown in one place**, the address bar or the prompt
  (`statusIn`), and `status` is what's shown of it.
- **Labels are a name, not a sentence**, as in the platforms' own settings.
- **It's plain JSON.** Comments would be lost when the window writes it, so they aren't
  taken. Writing it sorts its names. If it's a link, as to a repository of dotfiles,
  what it leads to is written, and the link stays.
- **It's read as a page loads, and when its window gets the focus** (`settings-file.js`).
  Nothing watches it: whoever has edited it comes back to the console to see. What a
  page changes, the other windows are told of (a `BroadcastChannel`).
- **A mistake changes nothing.** If it can't be read, all stays as it was, the page
  says where the mistake is, and the file isn't written to. If one setting can't be
  what it says, that one is as usual.
- **VS Code's extension has its own**, in VS Code's settings. Those that are the same
  have the same names.
- **Experiments** (`experiments`) are what's being tried, off unless they're turned on: an action or a
  look that belongs to one asks whether what it's part of is on, as `trying("sidebar")`. Which experiment
  each is of is in one table (`EXPERIMENTS`): `sidebar` and `panes` are of `layout`. It's asked each time, as they change while windows
  are open. The server isn't told of them, and a style sheet goes by the class
  `trying-layout` of the root of a console's window. Phones (`phone`) has a row of its own under it, their address
  (`phoneAddress`), which the app goes by ([phone](phone.md)). `srgb`, on Windows, is only the app's, as it starts:
  WebView2 doesn't convert colors for a screen that shows more than sRGB, as most apps there don't. `manual` is
  [man pages at the prompt](man-pages.md). One that's kept loses its name here, and is just there; one that isn't goes.
- **What isn't a setting:** where the last window was, and how far its text was zoomed
  (`window.json`), recent folders (`folders.json`; see The address, in [window](window.md)), conversations (`conversations.json`; [agent](agent.md)), and the side panel's place and size. Those are kept as they're
  left. Zooming starts from `fontSize`, and Reset Text Size goes back to it.
