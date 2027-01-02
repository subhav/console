The VS Code extension
=====================

Status: in use (`vscode/`).

```
 page (webview)  ──postMessage──▶  extension  ──stdio──▶  console server
```

It's the client in `web/`, as it is, with a page of its own
(`vscode/webview`) in place of the app's, and an extension
(`vscode/*.js`) in place of the app. Neither side of the repo depends on it:
`go run ./cmd/console` builds and runs with no trace of it, and
`vscode/test/server.test.js` checks that the page imports none of the app's
modules, and that the client has nothing of VS Code's. There's no build step,
as in `web/`: from the repo it uses `../web`, and `npm run package` copies
that in, with a server.

What VS Code does
-----------------

What the platform has, the extension uses, and the page leaves out:

| In the app | In VS Code |
|---|---|
| Windows | The panel, and editor tabs, which split and move to other windows |
| The status bar | The prompt says what VS Code can't (see below); a note, like "Copied", is one of VS Code's own in its status bar |
| The session picker | A quick pick |
| Light and dark, the accent, the fonts | The theme's colors and the editor's font (`webview/theme.css`); syntax, whose colors a page isn't given, has the console's own, light or dark |
| Opening files: the server, or a window to show one | An editor, at the line |
| `$BROWSER` | VS Code's own way, which asks first |

The shell's state
-----------------

There's no item in the status bar: there may be several consoles, and it could
only speak for one. Each console has its own state at the right of its prompt
(`promptShows`, in `web/src/console/console.js`): the environments its shell is in. The
folder is there already, and the branch is VS Code's to show, unless the setting
`raggedyConsole.prompt` says otherwise. In the app and a browser's tab it's in
their bars, or at the prompt if the user has it there (`statusIn`, in
`web/src/app/settings.js`).

Keys
----

VS Code is sent every key pressed in a page, even one the page has acted on.
So the page stops those the console took, and VS Code gets the rest. The
console leaves it some it has a use for in the app (`VSCODE_KEYS` in
`webview/main.js`): keys for windows, files and the workbench are VS Code's,
and those for the shell and text in front of the user are the console's. A
program reading keys gets plain Ctrl keys, as in VS Code's terminal, and VS
Code those with Shift.

Copy, cut, paste and undo go the other way: in the desktop app, VS Code stops
the browser's own and sends the page a command to do it. The console's own
undo (CodeMirror's) comes first, so it's done once. Ctrl-Shift-V isn't one of
VS Code's, so the extension binds it.

Focus
-----

- As the palette closes, VS Code gives the focus to its editor area, even if
  it was in the panel. No page can tell or help it: any extension's view in
  the panel has this. Ctrl-Alt-backquote goes back. And so a command is for the
  console last typed or clicked in, not the last to get the focus.
- VS Code's keybindings can't tell that a view in the panel has the focus, so
  the page says (`raggedyConsole.focus`, `raggedyConsole.panelFocus`).
- A console restored as the window reloads doesn't take the focus.

Sessions
--------

The page keeps its session's ID and folder in VS Code's state for it. A page
that loads again (the window reloaded, its tab moved to another window, VS
Code started again) attaches to its session, if that hasn't ended, or else
starts a shell in the folder. As its tab closes, the
extension says goodbye (`bye`), so the session waits a minute, as the app's do.
As VS Code closes, it says nothing: whether the session stays is its own to know.

Its sessions are its own (`console server -private`): the app doesn't list them,
and one ends a minute after its page goes even with no goodbye, as when VS Code
closes, or is killed. It can attach to one of the app's.

Private is the running session's state, and two commands change it. *Keep
Session When VS Code Closes* (`keep`) makes it one like the app's, which others
can attach to and which stays when its client is lost; *End Session When VS Code
Closes* (`private`) undoes that. *Detach Session* leaves it running and closes its
place, and it isn't private after.

The setting `raggedyConsole.keepSessions` says which new ones start: `never` kept,
kept if `remote`, or `always`. Remote is what VS Code says is (`env.remoteName`),
SSH and tunnels alike, but for WSL, which is on the user's own computer.

What becomes of a remote window's, tried with VS Code's own server (1.151):

| | The extension | A private session | One kept |
|---|---|---|---|
| The connection is lost, and comes back in time | Runs on, there | Stays | Stays |
| It's lost for longer than VS Code waits (3 hours, unless `--reconnection-grace-time` says) | Ends | Ends a minute after | Stays |
| VS Code's server dies or is killed | Ends | Ends a minute after | Stays |

In the last two, the window has to be reloaded, and attaches again to the
sessions still there. But after its server has died, VS Code doesn't bring back
editor tabs, only the panel: *Attach to Session...* lists what was in them.

Not done
--------

- Dropping a file on the console to type its path: VS Code lets a page have
  what's dropped only with Shift held.
- Shells on Windows itself, as in the app. A folder there has to be opened in
  WSL.
- VS Code's shell settings (`terminal.integrated.*`), such as its
  environment, don't apply.
