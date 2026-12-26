# Settings

The app's settings are in `settings.json`, in the folder it keeps for itself:
`~/.config/raggedy-console` on Linux, `~/Library/Application Support/raggedy-console`
on a Mac, and `%AppData%\raggedy-console` on Windows. They're of the computer the
window is on, not of the hosts it goes to. There's no dialog for them yet.

- **`web/src/settings.js` is the table of them**: what each is as usual, and what it
  may be. The app only reads and writes the file (`app/settings.go`). A setting that
  the app itself needs, before there's a page, would be the first to change that.
- **The file has only what the user has set.** One set back to the usual is taken out,
  so a better default reaches everyone else. Names it has that we don't know stay:
  they may be of another version.
- **It's plain JSON.** Comments would be lost when a dialog writes it, so they aren't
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
- **What isn't a setting:** where the last window was, and how far its text was zoomed
  (`window.json`), and the side panel's place and size. Those are kept as they're
  left. Zooming starts from `fontSize`, and Usual Text Size goes back to it.
