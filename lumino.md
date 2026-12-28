# Lumino

[Lumino](https://github.com/jupyterlab/lumino) is the library under JupyterLab's
windows: docked panels, tabs, menus, keys and a command palette. We don't use it. This is
what it has, what a trial of it showed, and what is still to be found out. The trial is
throwaway code, in `lumino/`; nothing of it is in the console.

**Where it stands:** if consoles are to be side by side, its dock panel looks like the
better choice than writing our own. Nothing else in it is worth changing over to, so far.
Dragging a tab into another window should be tried before it's decided.

## Part by part

It's a set of parts, and one can take the dock panel and leave the rest.

| Lumino's | Ours | |
| --- | --- | --- |
| `DockPanel`: tab bars split any way, dragged between, saved and restored | None. One strip, and a panel | **Worth having**, if there's to be side by side |
| `TabBar` | `tab-strip.js` | Comes with the dock panel, and would replace most of ours |
| `Menu`, `MenuBar` | The system's menus on GTK and macOS, a drawn one on Windows | Keep ours: its are always drawn by the page |
| `CommandRegistry`: commands, and keys chosen by CSS selector | `actions.js`, `keymap.js` | Keep ours: it's one table, which the notes and VS Code's keys come from too |
| `CommandPalette` | `picker.js` | Keep ours: it's also the list of sessions and folders |
| `Widget`, its messages and signals | Lit's elements | Only as the wrapper that each view in a dock panel needs |

## The trial

The same small workspace was made twice: tabs, splits, and a sidebar to drag to and from.
One extends our tab strip, and the other uses `DockPanel`. Both were driven with the same
drags of a real mouse, in Chromium.

![Ours and Lumino's after the same drags, on GNOME, macOS before 26, macOS 26 and Windows](images/lumino.jpg)

| | Ours | Lumino 2.11.0 |
| --- | --- | --- |
| Code of ours | 240 lines more, beside the strip's 182 | 128 lines, in place of most of the strip |
| To download | Nothing | 52 KB zipped, 204 KB not |
| The drags | Right after three rounds of fixes | Right the first time |
| Left wrong | A tab dragged out leaves its console in sight, and after restoring a layout, tabs no longer drag | Tabs on Windows are a few pixels high |

- **It can look like ours.** `TabBar.Renderer` draws each tab, so it can have our tabs'
  markup, and then our style sheets fit, with its names added to them. Each platform's
  height for the bar had to be given again.
- **It leaves consoles where they are in the page**, and only moves them about on it. None
  of the pages in the trial was loaded again by a drag, a split or a restore.
- **The sidebar works with it.** Anything can be dragged in, and its tabs can be dropped on
  anything that listens for its drags.
- **What it saves is the odd cases**, more than lines: a drop right on a divider, or at the
  edge of the window rather than of a pane. Those are what ours got wrong.
- **Two halves or a whole grid** is the same code with it. With ours, only two halves would
  be less.

## What it costs

- A second way of drawing: its tabs are its own virtual DOM's, not Lit's. An icon in a tab
  had to be drawn by Lit inside of it.
- Tabs move as it has them move. It starts a drag after 5 px, as ours does, and takes a tab
  out of its bar at 20 px, where ours is 32.
- One more thing to keep up with, though JupyterLab depends on it too. It's BSD-3, which
  goes with the GPL.

## Not tried

- **Dragging a tab into another window**, or out into one of its own. We have this, and its
  drags are within one page. It's the likeliest to be awkward, and if it can't be done well,
  that's a reason to stay with ours.
- A tab turning into a sidebar's row on the way.
- Our menu on a tab. A middle click closes one in its code, as in ours.
- Real consoles in it, and with them the focus and the keys: the trial had plain pages.
- WebView2, WebKitGTK and WKWebView. It was all Chromium.

## Others

[Dockview](https://github.com/mathuo/dockview) does the same, under the MIT license and with
no dependencies, and is 93 KB zipped. It wasn't tried. Golden Layout wasn't looked at again.

## Running it again

From a checkout of this branch, with the console's beside it as it was at `825cfc2`:

```bash
bash lumino/run.sh ~/console /tmp/lumino
```
