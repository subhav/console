# A settings dialog

Built, on `claude/settings`, with the settings themselves (its `notes/settings.md`): one
page, as mocked up here, but in a window of its own and called Settings on every
platform. The font is typed and not chosen from a list, and what's shown of the shell's
status is chosen apart from where. Once there are about four groups, they'd be a list down
the side, the same on every platform.

![GNOME, Windows and a Mac](images/settings.png)

The window's other dialogs, its buttons and its lists were made plainer first, on
`claude/prototype` (`notes/window.md` there).

## Details

To decide:

- **Light or dark**, apart from the system's, is the next one people would look for. The
  style sheets ask the system, so all of them would have to change.
- **Fonts to choose from**: a page can't list the monospace ones without asking the
  user first, so the app would.
- VS Code has four settings of its own, and a dialog for them already.

To add:

- **The tab bar with a single tab**: shown or not, on every platform. Now it's as each
  platform has it: always there on Windows, whose title bar it is, and from the second
  tab on elsewhere. Without it, Windows would need another title bar, such as the address
  bar with the tabs below ([sidebar.md](sidebar.md)).
