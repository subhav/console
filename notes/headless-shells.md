Headless shells
===============

The console runs commands in a shell that has no prompt or line editor of its
own. How each shell serves it is that shell's driver (`internal/shell`): a
command server in the shell's own language for bash, zsh, fish and sh
([PowerShell](windows-shells.md) too, whose console asks it for commands), and for
Oils' osh and ysh, the headless mode they come with, over FANOS (netstrings
on a Unix socket, each with three file descriptors: the stdin, stdout and
stderr to evaluate it with).

A headless shell protocol (HSP) would be one way for all of them. This is what
the two approaches say it needs.

What FANOS gets right
---------------------

- Sending descriptors with each command. The terminal, the pipe for stderr and
  one for an answer are whatever the client says, for each request, so its
  own questions never mix with a command's output. The command servers keep
  spare descriptors open, and hide them from commands, for the same.
- Code is data: no quoting to get it through the shell's parser as one line,
  and nothing else read from where commands come from.
- The shell needs no functions of the client's to run a command.

What's missing
--------------

With osh 0.38.0. A controlling terminal isn't: the client can start the shell
with one.

- **A status.** A reply says `OK`, whatever the command did. We evaluate a
  function after each command for its status, directory and variables. After
  a syntax error even `$?` is the last command's.
- **Interrupts.** SIGINT ends the shell, which has no prompt to go back to. Our
  trap turns it into an error that unwinds the command. But a shell that gets
  it while it waits to read the socket exits all the same, and a client can't
  know when that is: ^C pressed as a command ends would end the session. So we
  keep something in the socket for it to read whenever a signal may come (see
  `ask` in `oils.go`). The protocol should have a request for it, or the shell
  should ignore SIGINT between commands.
- **Job control.** Commands share the shell's process group: ^C reaches
  background jobs too, what's running has no name to show, and Stop can only
  signal every process in the session. Nothing can be suspended (^Z).
- **Its descriptors.** Those it received stay open under low numbers, where a
  command can hit them: `exec 3>&-` ends the session.
- **Startup files.** They run before the first message, with the socket as
  their stdout. We turn them off, and evaluate them ourselves.
- **History.** None is kept, and `history` isn't there. We read and append to
  the shell's file.
- **Large messages.** The shell takes a message in a single read, and aborts if
  that isn't all of it. We send long commands as files to source.
- **Completion** is there, as a command (`compexport`), but it gives whole
  lines, with nothing about what each candidate is.

What it should have
-------------------

- Requests, with descriptors: run (a command, with its status and the state
  after it as the answer), complete, history, interrupt.
- State after each command, by names the client gives: the directory, some
  variables. It changes the prompt, so it's always wanted.
- Two ways of being done: the shell's word, and the end of the output. Output
  goes through the terminal, where the answer can overtake it. We write a
  marker after it, on the terminal and stderr both.
- Startup files run with the terminal, after the connection is up, so that
  one that hangs, or asks something, can be seen to.

Who reads the requests
----------------------

The command servers aren't all loops of ours. What can be depends on what ^C
does in each shell, as ^C has to end the command and not the server:

| Shell | What reads requests | After ^C |
| --- | --- | --- |
| bash | bash's prompt, as lines of bash | bash drops the line, and is back at its prompt |
| sh | sh's prompt, likewise | the same |
| zsh | `source`, of a pipe of lines of zsh | an `always` block around the command catches it |
| fish | a loop in fish, of NUL-separated fields | fish drops the loop too; its line editor starts it again |
| osh, ysh | the shell's headless mode | a trap raises an error, which ends what was sent |

A loop reading fields is the cleaner interface: nothing has to be quoted as
code. fish needs one, as it reads all of a pipe before it runs any of it. bash
doesn't, and has no way to keep one through ^C that is as good as its prompt.
Tried with bash 5.2:

- **A loop in the rcfile.** ^C ends it, and leaves bash at its prompt.
- **A loop, and `trap 'return 130' INT` with an `ERR` trap.** `if f` and
  `f || g` go on as if `f` had ended by itself, since `ERR` doesn't run there.
  Commands are run in a function, so `declare` makes locals.
- **A loop, and a `DEBUG` trap with `extdebug`,** as bashdb, bash's debugger,
  works: the INT trap sets a flag, and while it's set `DEBUG` answers 2, which
  returns from the function or source it's in. That gets out of loops and nested
  functions, in `if` too. But `read` can't be interrupted, as no command
  starts that would run the trap. A program's ^C isn't the shell's: a function
  goes on after its `sleep`, unless any status of 130 is taken for ^C. A user's
  own `DEBUG` trap (bash-preexec's) replaces ours. `break 9` and ^Z end the
  loop. An empty `for` loop takes ten times as long.
- **A loop in `PROMPT_COMMAND`,** which bash runs again after ^C. No traps, and
  ^C works for all of those. But `break 9` ends the loop, ^Z drops the rest of
  the line, and with ^C at random moments it got stuck.
- **`PROMPT_COMMAND` reads one request,** and stdin has the same line over and
  over, which runs it. Everything above works, but for two channels where one
  will do, and a stdin that means nothing. Quoting a command as `$'...'` is one
  small function, so that's no gain.

A plain sh
----------

BusyBox's ash and dash are for hosts with nothing else, such as routers and
small containers, so they aren't among the other shells a tab can have; `-shell
sh` asks for one. They have no hook to run after each command, and an error or
^C abandons all of the line it's in. But then they read the next one. So a
command is two requests: one that runs it, and one, sent once it has started,
that says how it ended.

What's different from bash: `return` at the top ends the shell, as it does at
their prompts; completion knows commands, files and folders, not options; and
history has a line for each line of a command, as BusyBox's file does. dash
keeps none between sessions.
