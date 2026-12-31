Man pages at the prompt
=======================

An experiment (`manual`). F1 opens a box with what the man pages say of the word at
the cursor, or else the one before it: an option's whole entry, or what a command or a
subcommand is. It's there till F1 again, Escape, or typing on. In a completion list,
it's of the one selected, and follows the selection.

What may be typed is the shell's to say, so completion is asked of it. What an
option means is in the system's manual, which is no shell's, so the session reads
that itself (`internal/manual`), on the host, as it's asked.

- **Pages are read as `man` shows them**, with lines as long as paragraphs. Their
  source comes in several languages, but shown, all are laid out alike: an option
  starts a line, and what explains it is further in. Of 1,273 options fish offers for
  13 common commands, that finds 1,226. Most of the rest aren't in the page.
- **Which page:** the command's, or its subcommand's, `git-log` for `git log`, if
  there's one. Nothing is said after a command that runs another, such as `sudo`, as the
  options may be that one's.
- **Letters together** (`-la`) are explained by the last, as shells describe them in completion.
- **`--help` isn't run.** It would run a program for having been looked at in a list.
- **What it gets wrong:** an alias or a function, or a shell's own command, that has the
  name of a command with a page: it's that page that's shown, and it says which. A
  subcommand that's only described in its command's page (`systemctl status`) isn't found.
  `man` is run with the environment that the session started with, not the shell's now.
- Not tried: macOS, whose `man` shows pages by another program.
