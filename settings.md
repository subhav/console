# A settings dialog

The settings themselves are built, on `claude/settings`: a file, and windows that
follow it (its `notes/settings.md`). This is the dialog for them.

![GNOME, Windows and a Mac](images/settings.png)

- "Settings…" in the menu, by Ctrl-, (Cmd-, in a Mac's app menu); GNOME calls them
  Preferences. It has only what the file has, from the same table.
- What's changed holds at once, in every window, as each platform's own settings do:
  no OK or Cancel. What's set back to the usual leaves the file.
- `settings.json` opens it, for those who'd rather edit.

It waits until there are enough settings to divide, about four groups. Then the
groups are a list down the side, instead of one page to scroll (as mocked up). It's
the same on every platform, each of which has it in its own Settings app: a flat
list, so it needs no tree. Only its style is the platform's.

## Dialogs as markup

The dialog could be where the window's own parts get simpler, and not one more of them.
There are three kinds of dialog with it (About, the question before opening a program, and
this), and the first two each make, show and remove their own.

- **One way to show a dialog**: given its markup, it's shown, and answers with the button
  that closed it. What its markup is made of is the browser's: `dialog`, `form`, `label`,
  `select`, and a checkbox drawn as a switch.
- **A setting is a row of markup, with no code of its own.** Its control is named for the
  setting, and one listener on the form saves what changes:

  ```html
  <label class="row">Size <input type="number" name="fontSize" min="6" max="48"></label>
  ```

- **Each platform's sheet draws a row, a group and each control once**, for any dialog.
- **Buttons** are styled apart in about six places (`.tool`, the panel's header, dialogs,
  notes, lists, the window's own). Two or three kinds would do.
- **Lists**: the address's list and the picker's each keep what's selected, and move
  through it, by themselves. That could be one element.

The dialogs alone are small, so that saves little code. The buttons and lists are where
there's some to be saved. The tabs, the address and dragging, which are most of it, stay.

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
