# PowerShell, and sessions on Windows

Whether the console could run commands on Windows itself, not only in WSL or over ssh.
It can: this is built, and on `claude/experiments`, with PowerShell 7 and 5.1 and Git's
bash. Its `notes/windows-shells.md` has what came of it. What follows is from before, when
it was to be found out, but for the next part.

## A Windows host, over ssh

Not built, and not pressing. Tried on GitHub's Windows Server 2022 and 2025, with the OpenSSH
server that comes with Windows, `console.com` already there, and sessions started by
`ssh host console.com server`.

**What works as it is:** sessions, PowerShell and Git's bash in a console of ours, ^C too, though such a
login has no desktop. The shell package's tests pass when run over ssh.

**What needs a flag:** sessions ended with the connection. The server has each login in a job, which
ends all in it, but lets a program be started outside (`0x2800`: `KILL_ON_JOB_CLOSE` and
`BREAKAWAY_OK`). With `CREATE_BREAKAWAY_FROM_JOB` in `detach` (`cmd/console/server/system_windows.go`),
a session was there after its connection was closed, or lost, and could be attached to
again. Where a job doesn't allow it, a program with the flag doesn't start, so
`QueryInformationJobObject` has to be asked first.

**What's left:**

- **Which system it is.** `runCopy` is a line of sh, and ssh there runs `cmd`, unless it's set to run
  another. `echo $env:OS %OS%` has `Windows_NT` in its answer from `cmd`, as tried, and should from
  PowerShell. That's one more login the first time, and then remembered.
- **Copying the console there.** It's one file, `console.com`, of some 13 MB. `cmd` can't take a file by stdin as it
  is, so by PowerShell, or `sftp`. An app on Linux or a Mac would have to come with it.
- **Opening things on the host.** A session there says it has a desktop, and it has none.
- **On the host**, a user has to turn on the OpenSSH server, an optional feature, and add a key. An
  administrator's goes in a file apart, `administrators_authorized_keys`.

## PowerShell as a shell

It would be another driver in `internal/shell`, as fish is. PowerShell 7 runs on Linux, so
all of this can be tried there first, on the terminal we have.

- **Commands**: a loop that reads requests, as fish's. To find out: what ^C does to it,
  and that programs still get the terminal itself, not a pipe, when run from it.
- **Completion** is there to be called: [`TabExpansion2`](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/tabexpansion2)
  takes a line and a position, and gives a list.
- **stderr**: its own errors are objects, in a stream of their own, which it draws itself.
  Programs' are a file, as anywhere.
- **Output is objects** too. Drawn as text first; a table that's a table is for later.

The ISE is no model for the rest. It's [no longer developed](https://learn.microsoft.com/en-us/powershell/scripting/windows-powershell/ise/introducing-the-windows-powershell-ise),
and stops at PowerShell 5.1.

## Windows under it

What we ask of Unix, and what there might be instead:

| Here | On Linux | On Windows |
| --- | --- | --- |
| A terminal | a pty | ConPTY |
| What a program wrote, as it wrote it | the pty has it | ConPTY used to draw a screen, and send that. Since Windows Terminal 1.22 it [passes escape sequences on](https://github.com/microsoft/terminal/pull/17510). That can be shipped with an app; Windows' own is only as new as Windows |
| stderr apart | a pipe | Perhaps a pipe too: a process can be started with other handles. Whether PowerShell does so for what it runs is to be tried |
| Reading a line, keys, or a password | the terminal's modes | the console's modes, asked by a process in it |
| Waiting for input | a read that's refused | nothing known |
| The command in front, and its ^C | process groups, signals | none: ^C goes to all in the console. Ending a command with all it started takes a job object |
| Sessions that outlast the app | a process, and a Unix socket | the same; Windows has those sockets |
| A resize | nothing is sent again | ConPTY draws the screen again, which would come as output |

The last, and programs that write by the old console functions and not by escape sequences,
matter most: our lines come from what was written, and there a program may only have changed
a screen.

**A first test** is small, and answers most of it: a Go program on Windows with a ConPTY and
a pipe for stderr, which runs a few commands (`git log`, `ipconfig`, `cmd /c dir`, `python`,
a progress bar), resizes, and keeps what arrives. It takes Windows to run.
