Keyboard
========

Status: in use. The tables below are written from `web/src/console/keymap.js`,
a console's keys, and `app-keymap.js`, the app's, which the code binds from,
so they're what the console does.

This is a shell GUI, not a terminal. Its keys follow the platform's
conventions first (CUA on Windows and Linux, Apple's on the Mac), and keep
a shell or terminal habit only where it's worth it and doesn't fight them.

Rules
-----

1. **The platform comes first.** Ctrl-F finds, Ctrl-A selects all,
   Ctrl-Z undoes, Ctrl-Backspace deletes a word. On a Mac, Cmd is for the
   app, and Ctrl-letters are the text system's Emacs-style editing keys,
   so readline's keys mostly work there already.
2. **A terminal habit stays only if** the key means nothing natively in
   our context, or the clash is settled by something the user can see.
   Kept: Ctrl-C interrupts (with text selected, off a Mac, it copies, as in
   Windows Terminal and VS Code), Ctrl-D sends EOF on an empty line,
   Ctrl-Z suspends the running command from one,
   Ctrl-\ stops, Ctrl-R searches history, Up and Down go through history
   from the first and last line, Tab completes, Ctrl-L goes back to the
   prompt, Alt-Backspace deletes a word everywhere, and Ctrl-J and Ctrl-K
   move to the next and previous command, everywhere, as Ctrl-Down and
   Ctrl-Up do (j and k as in vim; on a Mac this takes Ctrl-K from
   kill-line). Not kept, off a Mac: readline's Ctrl-A,
   E, B, F, K, U, W, Y, T.
3. **Ctrl-Shift is the app's, wherever the focus is,** as in terminal emulators;
   on a Mac, Cmd is, which leaves Ctrl to the terminal. On Windows and Linux plain
   Ctrl has to do for both: it's the app's too, but only where the shell, or a
   program reading keys, doesn't need it. So there, a key of the app's that it may not
   get has one with Ctrl-Shift that does the same, and no other meaning:
   Ctrl-Shift-T is a new tab, as Ctrl-T is, and not the last one again, as in
   a browser. Ctrl-L is a terminal's, so Ctrl-Shift-L is a browser's Ctrl-L,
   the address; so is Alt-D, but where a program gets it.
4. **Single letters only in selection mode,** where there's no text to
   type into. Any other character typed there goes to the prompt, so
   clicking a command (which selects it) and then typing still types.
5. **No key changes meaning with state the user can't see.** A key with
   nothing visible to show for it gets feedback: copying a command says
   so, in a note over the window or in the status bar.
6. **A key does what a visible control does.** No key for an action the
   UI doesn't show. (`q` to close a pager went: the pager is invisible
   here, and ending it is stopping the command, which Ctrl-C and the stop
   button do.)

7. **A program reading keys gets them,** as a terminal sends them, with
   nothing between: it's in non-canonical mode (a REPL, a menu, fzf,
   `read -n1`), shows what's typed itself, and its cursor is where typing
   goes. (Not one that reads a line in GNU readline, such as bc, gdb or
   python's basic REPL: the server drives readline, so that gets lines
   from the prompt, with Tab completing through readline, as any program
   reading lines does.) The app keeps only what rule 3 gives it, Cmd on a
   Mac and Ctrl-Shift, as terminal emulators do; Ctrl-Tab and Ctrl-, (Settings),
   which terminals have no code for; what sizes the text; and Ctrl-\, which stops
   the program even if it has the terminal's signals off, as programs
   reading keys often do. Every other Ctrl key is the program's, as a
   terminal sends it: Ctrl-C is ^C (which interrupts, as in a terminal),
   Ctrl-V is ^V (vim's block selection), and Ctrl-J, Ctrl-K and Ctrl-L
   move fzf and clear REPLs. Alt keys are the program's too, as Meta: ESC
   first. On a Mac, Option with a character types it instead (Option-F
   is ƒ), as Terminal.app does unless told to use Option as Meta.

A new key goes in one of those and must follow these; `npm run keymap`
updates the tables here, and `npm test` fails until it's run.

Keys
----

<!-- keymap: written by `npm run keymap` from web/src/console/keymap.js and app-keymap.js -->

### Everywhere

| Action | Windows, Linux | Mac |
|---|---|---|
| New window: a new shell on this machine, in the same folder if the window is on it too. (In a browser's tab, the browser keeps these) | `Ctrl-N`, `Ctrl-Shift-N` | `Cmd-N` |
| Command palette: what the window can do, and the sessions and hosts to go to | `Ctrl-Shift-P` | `Cmd-Shift-P` |
| Find; on a selected command, in that command only. At the end of the prompt's line with a suggestion after it, accepts that instead (as fish) | `Ctrl-F`, `Ctrl-Shift-F` | `Cmd-F` |
| Next match | `Ctrl-G`, `F3` | `Cmd-G`, `F3` |
| Previous match | `Ctrl-Shift-G`, `Shift-F3` | `Cmd-Shift-G`, `Shift-F3` |
| Interrupt the running command (^C). Off a Mac, with text selected, copies it instead. With nothing running, copies the selected command, or else clears the prompt (Ctrl-Z brings it back) | `Ctrl-C` | same |
| Copy the selected text, or else the focused command and its output | `Ctrl-Shift-C` | `Cmd-C` |
| Paste | `Ctrl-V`, `Ctrl-Shift-V` | `Cmd-V` |
| Stop the running command: SIGINT, then SIGTERM, then SIGKILL | `Ctrl-\` | same |
| Select the previous command | `Ctrl-↑`, `Ctrl-Shift-↑`, `Ctrl-K`, `Ctrl-Shift-K` | `Cmd-↑`, `Ctrl-K` |
| Select the next command; past the last, back to the prompt | `Ctrl-↓`, `Ctrl-Shift-↓`, `Ctrl-J`, `Ctrl-Shift-J` | `Cmd-↓`, `Ctrl-J` |
| Back to the prompt; again, to the end, the prompt in its usual place; again, the prompt to the top of the view, as clear does | `Ctrl-L` | same |

### At the prompt, and in a running command's input

| Action | Windows, Linux | Mac |
|---|---|---|
| Run the command, or send the line to the running one | `Enter` | same |
| New line | `Shift-Enter` | same |
| Complete the word, as bash does | `Tab` | same |
| Show what the man pages say of the word at the cursor, or the one selected in a completion list; again, hide it (an experiment) | `F1` | same |
| Hide that | `Esc` | same |
| Up a line; from the first, the previous command in history (starting with what's typed) | `↑` | same |
| Down a line; from the last, the next command in history | `↓` | same |
| Search history, fuzzily | `Ctrl-R` | same |
| On an empty line: end of input (EOF): to the running command, or else the shell, which exits, closing its tab or window. Otherwise, on Windows and Linux, as Cmd-D on a Mac | `Ctrl-D` | same |
| On an empty line, with a command running: suspend it (^Z), for fg or bg. Otherwise, off a Mac, undo | `Ctrl-Z` | same |
| Select the word at the cursor, then its next match, with another cursor (as VS Code) |  | `Cmd-D` |
| Delete the word before the cursor | `Alt-Backspace` | `Option-Backspace` |
| At the end of the line, accept the suggestion after it (fish); elsewhere, move as usual | `→`, `End`, `Ctrl-E` | `→`, `Cmd-→`, `Ctrl-E`, `Ctrl-F` |
| At the end of the line, accept the suggestion's next word; elsewhere, move a word | `Ctrl-→` |  |
| On an empty line, back to the last folder (fish's prevd); otherwise, a word left | `Alt-←` | `Option-←` |
| On an empty line, forward a folder again (nextd); otherwise, a word right, accepting the suggestion's next word at the end | `Alt-→` | `Option-→` |
| The platform's own editing keys | `Ctrl-A`, `Home`, `Ctrl-←`, `Ctrl-Backspace`, `Ctrl-Delete`, `Ctrl-Y` | `Cmd-A`, `Ctrl-A`, `Ctrl-B`, `Ctrl-T`, `Cmd-Backspace`, `Cmd-Z`, `Cmd-Shift-Z` |

### In a running program that reads keys (a REPL, a menu, fzf)

| Action | Windows, Linux | Mac |
|---|---|---|
| Copy the selected text | `Ctrl-Shift-C` | `Cmd-C` |
| Paste, as if typed | `Ctrl-Shift-V` | `Cmd-V` |
| Find | `Ctrl-Shift-F` | `Cmd-F` |
| New window | `Ctrl-Shift-N` | `Cmd-N` |
| New tab, or close the tab, in the app's window | `Ctrl-Shift-T`, `Ctrl-Shift-W` | `Cmd-T`, `Cmd-W` |
| Edit the address, in the app's window | `Ctrl-Shift-L` | `Cmd-L` |
| Next tab, or the previous one, in the app's window | `Ctrl-Tab`, `Ctrl-Shift-Tab` | same |
| The first tab (to 8, the one at that place), or the last, in the app's window | `Ctrl-Shift-1`, `Ctrl-Shift-9` | `Cmd-1`, `Cmd-9` |
| Larger or smaller text, or the usual, in the app's window | `Ctrl-=`, `Ctrl--`, `Ctrl-0` | `Cmd-=`, `Cmd--`, `Cmd-0` |
| Command palette | `Ctrl-Shift-P` | `Cmd-Shift-P` |
| Keyboard shortcuts | `Ctrl-Shift-?` | `Cmd-Shift-?` |
| Settings | `Ctrl-,` | `Cmd-,` |
| Select the previous or next command | `Ctrl-Shift-↑`, `Ctrl-Shift-K`, `Ctrl-Shift-↓`, `Ctrl-Shift-J` | `Cmd-↑`, `Cmd-↓` |
| Stop it: SIGINT, then SIGTERM, then SIGKILL, even if it has the terminal's signals off | `Ctrl-\` | same |
| Go to the program, as every other key without Shift does, as a terminal sends it: ^C interrupts, as in a terminal | `Ctrl-C`, `Ctrl-V`, `Ctrl-L`, `Ctrl-↑`, `F3` | same |

### In a completion or history list

| Action | Windows, Linux | Mac |
|---|---|---|
| Move through the list | `↑`, `↓`, `PageUp`, `PageDown` | same |
| Next match, in a history search | `Ctrl-R` | same |
| Choose | `Enter`, `Tab` | same |
| Close the list | `Esc` | same |

### In the find bar

| Action | Windows, Linux | Mac |
|---|---|---|
| Next match | `Enter`, `↓` | same |
| Previous match | `Shift-Enter`, `↑` | same |
| In an empty box, finding in one command: find in all output | `Backspace` | same |
| Close the find bar | `Esc` | same |

### In selection mode (a command is selected: clicked, or moved to)

| Action | Windows, Linux | Mac |
|---|---|---|
| Scroll the output down a few lines | `↓`, `j` | same |
| Scroll the output up a few lines | `↑`, `k` | same |
| Scroll the output down a page; paged output reads on | `Space`, `PageDown` | same |
| Scroll the output up a page | `Shift-Space`, `PageUp` | same |
| Top of the output | `g` | same |
| Bottom of the output | `G` | same |
| Select the first command | `Home` | same |
| Select the last command | `End` | same |
| Fold the output | `←`, `h` | same |
| Unfold the output | `→`, `l` | same |
| Fold every command's output | `Shift-←` | same |
| Unfold every command's output | `Shift-→` | same |
| Find in this command | `/` | same |
| Back to the prompt | `Esc` | same |

### Left to the browser (its other shortcuts are off: see keepFromBrowser)

| Action | Windows, Linux | Mac |
|---|---|---|
| In a browser's tab, zoom | `Ctrl-=`, `Ctrl-+`, `Ctrl-Shift-+`, `Ctrl--`, `Ctrl-0` | `Cmd-=`, `Cmd-+`, `Cmd-Shift-+`, `Cmd--`, `Cmd-0` |
| Full screen | `F11` | `Ctrl-Cmd-F` |
| Reload, which attaches to the same session | `Ctrl-Shift-R`, `Ctrl-F5` | `Cmd-Shift-R` |
| Developer tools | `F12`, `Ctrl-Shift-I` | `Cmd-Option-I`, `Cmd-Option-J` |
| In a browser's tab, the browser's own tab keys, which a page can't turn off | `Ctrl-W`, `Ctrl-T`, `Ctrl-Tab` | `Cmd-W`, `Cmd-T`, `Cmd-Q` |
| Close the window, and its menu: Windows', even for a program reading keys (console.exe's window would let the page keep them) | `Alt-F4`, `Alt-Space` |  |

### Everywhere but in VS Code

| Action | Windows, Linux | Mac |
|---|---|---|
| Settings | `Ctrl-,` | `Cmd-,` |
| Keyboard shortcuts: the most useful of these; again, close them | `Ctrl-Shift-?` | `Cmd-Shift-?` |

### Everywhere in the app's window, which has tabs

| Action | Windows, Linux | Mac |
|---|---|---|
| New tab: a new shell on the same machine, in the same folder | `Ctrl-T`, `Ctrl-Shift-T` | `Cmd-T` |
| Close the tab; the last one, with its window | `Ctrl-W`, `Ctrl-Shift-W`, `Ctrl-F4` | `Cmd-W` |
| Next tab | `Ctrl-Tab`, `Ctrl-PageDown`, `Ctrl-Shift-PageDown` | `Ctrl-Tab`, `Cmd-Shift-}` |
| Previous tab | `Ctrl-Shift-Tab`, `Ctrl-PageUp`, `Ctrl-Shift-PageUp` | `Ctrl-Shift-Tab`, `Cmd-Shift-{` |
| Larger text, in the consoles | `Ctrl-=`, `Ctrl-+`, `Ctrl-Shift-+` | `Cmd-=`, `Cmd-+`, `Cmd-Shift-+` |
| Smaller text | `Ctrl--` | `Cmd--` |
| The usual size of text | `Ctrl-0` | `Cmd-0` |
| Edit the address: the folder to go to, or a host | `Ctrl-Shift-L`, `Alt-D` | `Cmd-L` |
| The tab at that place | `Ctrl-1`, `Ctrl-Shift-1`, `Ctrl-2`, `Ctrl-Shift-2`, `Ctrl-3`, `Ctrl-Shift-3`, `Ctrl-4`, `Ctrl-Shift-4`, `Ctrl-5`, `Ctrl-Shift-5`, `Ctrl-6`, `Ctrl-Shift-6`, `Ctrl-7`, `Ctrl-Shift-7`, `Ctrl-8`, `Ctrl-Shift-8` | `Cmd-1`, `Cmd-2`, `Cmd-3`, `Cmd-4`, `Cmd-5`, `Cmd-6`, `Cmd-7`, `Cmd-8` |
| The last tab | `Ctrl-9`, `Ctrl-Shift-9` | `Cmd-9` |

### In the settings' window

| Action | Windows, Linux | Mac |
|---|---|---|
| Close it | `Ctrl-W`, `Esc` | `Cmd-W`, `Esc` |

<!-- /keymap -->

In console.exe's window, WebView2 has the browser's keys off: the page does
full screen (asking the app) and reload itself.

There's one way to zoom in the app's window: the size of the consoles' text, as in
Windows Terminal or GNOME's, not of the tabs and bars (`text-size.js`). It's by
these keys, `Ctrl` and the wheel, or a pinch, on a trackpad or a touchscreen. A window of the app's own
keeps it, with its place, for the next. A browser can magnify a page as it's
pinched, but not only a part of one: not even a frame, in which a pinch magnifies the whole
page still. So the page scales the console as it's
drawn, which is as quick, and lays its text out at that size as the fingers
rest: programs are then told of one change of size, not of each on the way.

The developer tools are there unless it's built with `-tags production`.

Paging
------

A command writing to `$PAGER` shows its output as it's read: scrolling
toward the end reads on. While it waits on the reader, the input row at
the bottom says "Paused", held in view wherever the reading is. Once the
command has ended, all it wrote is there, so the prompt is below that. Stopping
it is stopping the command: Ctrl-C, or the stop button on its input line,
which sticks to the top while its output scrolls.
