# Raggedy Console

A shell in VS Code that's a notebook of commands, not a terminal: each
command has its own output, to fold, find in, copy and scroll through. Bash,
zsh, fish and Oils. Programs that need a terminal, such as vim, get one.

- **In the panel:** *Console: Focus on Console View*, or `Ctrl+Alt+`` `, which
  also closes it.
- **In editor tabs:** *New Console in Editor Area*, or `+` in the panel. They
  split, move and go to other windows as files do.
- **From the Explorer:** *Open in Console*, on a folder.

The prompt shows, at its right, what VS Code doesn't know of the shell: an active
venv or conda environment, a nix shell, a container. The setting
`raggedyConsole.prompt` says which, and can add the `git` branch or `jj` change.

A file and line in output (`main.go:12`) opens in the editor. Consoles come
back as the window reloads, with their shells still running; VS Code closed,
they end after a minute. To have one stay:

- *Detach Session* closes it here, and leaves it running.
- *Keep Session When VS Code Closes* is for one you go on using. It also stays
  if you lose the connection for so long that VS Code gives up on it.

The setting `raggedyConsole.keepSessions` keeps all new ones: on `remote` hosts,
or `always`.

*Attach to Session...* goes back to either, and so does the console's own app.

The console's keys are the shell's and the text's: `Ctrl+C`, `Ctrl+R`,
`Ctrl+F`, `Ctrl+L`, and `Ctrl+K` and `Ctrl+J` to go between commands. VS
Code's are the rest: `Ctrl+P`, `Ctrl+N`, `Ctrl+B`, `Ctrl+Shift` with
anything but `C` and `V`. A program that reads keys gets every plain `Ctrl`
key, as in a terminal.

It runs where your folder is: on Linux or macOS, in WSL, or over SSH. A
folder on Windows itself isn't supported: reopen it in WSL.

## From this repo

```
npm install
npm run server      # builds the console, for the extension to run
code --extensionDevelopmentPath=$PWD
```

It then runs the client in `../web` as it is; *Developer: Reload Window*
picks up a change. `npm run package` makes a `.vsix`, to install with `code
--install-extension`. `VSCODE=/path/to/code npm test` runs the tests in a
real VS Code.
