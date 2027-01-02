# PowerShell, and sessions on Windows

Whether the console could run commands on Windows itself, not only in WSL or over ssh.
It can: this is built, and on `claude/experiments`, with PowerShell 7 and 5.1 and Git's
bash. Its `notes/windows-shells.md` has what came of it. What follows is from before, when
it was to be found out, but for the next part.

## A Windows host, over ssh

Not built. Sessions run there, and after the login all of it goes over ssh's stdin and
stdout, as with any host. What's left is getting there:

- **On the host**: Windows' OpenSSH Server, which is an optional feature, and a key. An
  administrator's goes in a file apart, `administrators_authorized_keys`.
- **The first command** (`runCopy`) is a line of sh, and ssh there runs `cmd`, unless it's
  set to run another. It would take one for PowerShell, and it isn't known to be Windows
  until the first has failed: so two logins, or hosts that are remembered.
- **What's copied** is `console.com`, and with ConPTY, `conpty.dll` and `OpenConsole.exe`. An app
  on Linux or a Mac would have to come with them.
- **Sessions that outlast the connection**: Windows' sshd may end all that a login started,
  once it's gone. Not known, and the one to try first, as reattaching depends on it.

With the console installed there, `-ssh_console` may do already, but for its quoting, which is
sh's. GitHub's Windows can have an ssh server, and connect to itself, to try it on.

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
