# Ideas

Threads and mockups kept for later. Nothing here is decided, and the
mockups are only pictures. This branch has none of the console's code and
isn't meant to be merged; when an idea is built, its design goes in
`notes` with the code.

| Idea | Where it stands |
| --- | --- |
| [Building main again](main.md) | Decided, for later. The order is only a suggestion. |
| [Agents](agent.md) | A tab for one, and `console log`, are built on `claude/acp`. An overview is parked until there's a better reason for it. |
| [A sidebar for sessions](sidebar.md), and tabs side by side | Built, as an experiment, on `claude/experiments` ([the drag](images/sidebar-drag.mp4)). The mockups are for how it works; its look is from the platforms' own. |
| [Views of a session, as tabs](views.md): long output, a full-screen program | Talked over. Output is the one to try first. |
| [Lumino](lumino.md), for tabs side by side | Tried in throwaway code, and looks good for docking. Dragging between windows is still to be tried. |
| [Where to ask the host for a file](host-requests.md) | Decided: streams of their own (B), and built. |
| [The app's own windows with no port](in-process.md) | Decided: adopted, and built. |
| [A cell as an element of its own](cells.md) | Later, with a second kind of cell. |
| [Output that's more than text](rich-output.md): tables, pictures, questions | Talked over. Waits for real commands whose output wasn't enough. |
| [The console on a phone](phone.md) | Mocked up. Sessions and answering programs come first. |
| [Shortcuts instead of profiles](shortcuts.md) | On `claude/experiments`, but for pinning. |
| [Icons for programs](program-icons.md), in the sidebar and tabs | Mocked up. The sidebar first, in one color. |
| [A pinch that magnifies](zoom.md) the console, and doesn't size its text | Later. A rough version first. |
| [A settings dialog](settings.md) | Built, on `claude/settings`. |
| [PowerShell, and sessions on Windows](windows-shell.md) | Built, on `claude/experiments`, with Git's bash. |
| [Our own console host](console-host.md), in place of ConPTY, and one line between the shell and its terminal | Built, on `claude/console-host`, and ConPTY taken out there. |
| [Two programs, and a design that shows itself](programs.md): the app apart, names, the shell package, what Windows showed up | Partly agreed. After the branches are together. |
| [A bar you can change](bar.md) | Later. The bar itself is built. |
| [No status bar in a browser's tab](bar.md#no-status-bar-in-a-browsers-tab) | Later. |
| [VS Code's status bar](bar.md#the-shells-state-in-vs-codes-status-bar) | Mocked up. The prompt was built instead. |

## Making more mockups

`mock.mjs` opens the real app and draws pretend parts into it. From a
checkout of the console:

```bash
git show origin/ideas:mock.mjs > web/mock.mjs
```

```bash
cd web && node --test --test-force-exit mock.mjs
```

The other `mock-*.mjs` work the same way; the agents' need `claude/acp`, as it was at
`1131a0a`, and the settings' any,
and the sidebar's and tab bars' `claude/acp` at `962a80c`. The sidebar's draws a film's
frames, as it says at its top. The pictures go in `web/mockups`. Set `SEGOE_ICONS` to a copy of Segoe
Fluent Icons to have Windows' icons in them. `mock.mjs` relies on the page as it
was at `3dee2d3`, so it may need changes later.

## The demo video

`demo/` records a video of the console in use. It drives the real app's page
in a drawn window, on a made-up project and a made-up host, so nothing of
yours is in it. Its scenes and captions are in `demo/demo.mjs`. It needs
Playwright, ffmpeg, vim, and the fonts Inter and JetBrains Mono.

```bash
bash demo/run.sh ~/console /tmp/demo
```

It writes `/tmp/demo/demo.mp4`, with the waits for connections cut out.
With `EXTENDED=1`, it also shows completion, history, several cursors, and
programs asking for input and a password.

The screenshots in the console's README come from the same project:

```bash
bash demo/shot.sh ~/console /tmp/shot
```
