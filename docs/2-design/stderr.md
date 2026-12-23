Stderr
======

Status: a pipe, on purpose. A second terminal was tried and set aside.

Commands get a terminal as stdin and stdout, which is their controlling one,
and a pipe as stderr. That's how stdout and stderr are told apart. The cost is
that a program can see that stderr isn't a terminal, and some then do less.

What the pipe costs
-------------------

- `bash`, nested, isn't interactive: it asks for a terminal as both stdin and
  stderr. It runs the lines it's given, without a prompt, and ^C ends it. zsh
  and fish don't ask.
- Textual's apps and `$(… | fzf --height 40%)` don't draw properly: they draw
  on stderr. IPython has no colors or completion menu.
- cargo, wget and npm show no progress.
- `… | vim -` and `xargs vim` take no keys. Their stdin isn't a terminal, so
  they read stderr.
- `more` reads its keys from stderr, whatever stdin is, and spins till ^C.

For one command, give it the terminal as stderr:

    seq 100 | vim - 2<>/dev/tty

`<>` opens it to read too, which vim needs. Where stdin is still the terminal
`2>&0` does as well (`bash 2>&0`, with job control). What the command writes to
stderr is then shown as stdout. fish 3 has no `<>`; `2>&0` works there.

A second terminal
-----------------

With a pty of its own as stderr, all of the above works and the two are still
told apart. But it isn't the controlling terminal, and there can only be one of
those per session. What follows from that:

- **It's read from.** less opens stderr's terminal for its keys in preference
  to `/dev/tty`, so it, and git's pager, hang unless keys go there. Hiding it
  doesn't help: with a terminal that can't be read, less falls back but vim
  doesn't.
- **So it needs a rule for keys.** What worked: they go to stderr's terminal
  while a program has it in raw mode, and to the main one otherwise. "Only
  while the main one isn't raw" is wrong: sudo makes the main one raw to pass
  keys on, while the less it runs reads stderr's. Lines are never typed to it,
  and signals always go by the main one (TIOCSIG), as it has no foreground
  process group. Its modes and unread keys need resetting after each command.
- **Background jobs can take the keys.** This is what stopped it. The kernel
  suspends a background job that changes the modes of its controlling terminal
  (SIGTTOU), but not of another. After `less file &`, the next command's input
  goes to less. If the job turned signals off, as vim does, ^C goes to it as a
  key, and can't end the command in the foreground. Asking whether the job is
  in the foreground group doesn't tell: under sudo, less is in another session.
- **Nested bash** gets a prompt, but no job control, and says so. It also draws
  its prompt and what's typed on stderr, so all of it is marked as errors.

Doing without a controlling terminal isn't a way out either: emacs won't start,
and ^C has no foreground group to go to.
