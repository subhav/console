# The bar

Number 4 is built. The others are here in case we come back to them.

![Four bars](images/bar.png)

![The lists that open from them](images/lists.png)

## A bar you can change

What's in the bar could be a setting one day. The parts that went are
easy to bring back, as they're still actions: "Previous folder" and "Next
folder" are in the menu. Back would make more sense if the console did more
of a file manager's work. Here it runs a `cd`, so it does more than change
what you're looking at.

## No status bar in a browser's tab

The prompt can show the shell's state at its right, as it does in VS Code
(`promptShows`). If it did in a plain browser tab too, the status bar there
could go. It also has the host, the count of detached sessions, the button
that opens the palette, the shell's name, "Reads keys" and "Selection":
those would need another place, or to go.

## The shell's state in VS Code's status bar

![At the right of the prompt, before the folder, and in the status bar](images/vscode-state.png)

The first is built (`raggedyConsole.prompt`). The status bar was passed over,
and isn't an option either:

- There may be several consoles, and it can only speak for one.
- Beside the file's language, it reads as if it's about the file.

If it comes back, it goes on the right, with what's about the editor in use.
The left is for the whole workspace. Before the folder is where shells put it,
but a `.venv` goes by its project's name, so it says "project project".
