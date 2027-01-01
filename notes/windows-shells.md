PowerShell, and shells on Windows
=================================

An experiment, on a branch of its own: whether the console can run PowerShell,
and then, whether it can run on Windows itself, with no WSL or ssh. Both work, by
tests on Windows Server 2022 and 2025, with PowerShell 7 and 5.1, and Git's bash. cmd
could, and isn't built.

PowerShell
----------

It's the best fit of any shell so far. Its console asks a function,
[`PSConsoleHostReadLine`](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_psconsolehostreadline),
for each command line, since 3.0: that's where PSReadLine plugs in. `server.ps1`
plugs in there instead, and answers with the command Go asks to run. So the loop
that runs commands is PowerShell's own, where fish's had to be written again:
`$?`, `$LASTEXITCODE`, `$Error`, ^C, `exit` and `Get-History` are what they'd be at
its prompt.

What took finding out:

- **Its errors.** PowerShell writes them to the terminal, even with stderr a pipe,
  if it's interactive. It ends each command with `Out-Default`, so ours is a
  function that writes errors to stderr, and hands on the rest. Programs still
  get the terminal itself, as long as it has that name. It costs: 20,000 numbers
  take 1 s to show, not 0.4.
- **`$?`.** That function changes it, as it starts and as it ends, so it puts it
  back both times.
- **A status.** PowerShell has `$?`, and a program's `$LASTEXITCODE`, which stays
  when what fails next is no program. Each program sets it to a new object, though,
  if of the same number, so it can be told whether the last command did.
- **^C**, whenever it comes, stops the function that waits for requests, but only
  once it has read one. So what's read is kept until it's been acted on.
- **Incomplete commands.** PowerShell would ask for the rest. Its parser says
  which they are (`IncompleteInput`), so they're reported, and never run.
- **The terminal's modes.** .NET has it in raw mode while PowerShell itself runs,
  which looks like a program reading keys. It's taken for one only if something
  does read, or a program runs (`modeOf`).
- **What a command replaces.** Loading a profile again redefines `prompt`. Each of
  our three functions puts the others back.

Completion is the engine's own, `TabExpansion2`, by its parser: it says what part
is replaced, what kind each is, and describes them. PowerShell 3 was the first to
have it, so 5.1 does. It's what PSReadLine calls too. The ISE, whose source isn't
published, came with the same engine, and has nothing we lack.

A session starts in 0.6 s here, a command takes
8 ms more than what it does, completion 0.1 s the first time and then 13 ms.

Not as it should be:

- Off Windows, .NET asks where the cursor is, and we always say at the start of the
  last line. So progress bars leave a line for each step, and what's typed to `Read-Host`
  shows on lines of its own.
- A ^C in the first milliseconds of a command is lost, one in ten or so there; the next
  isn't.
- There's no job control, as with Oils: no ^Z, and no name for what runs.
- A command waits for a completion that's still being worked out; fish's is
  interrupted.
- What's typed is colored as sh's language is.
- Objects are shown as text.

### 5.1

The one that comes with Windows, and no newer one will: a PC may well have no
other. `server.ps1` is loaded as text, since Windows doesn't let script files run
until told to. It works as on 7: statuses, `$?`, errors apart, ^C, `Read-Host`, incomplete
commands, completion, history and folders.

- Programs' output was taken to be in the system's old code page (437), on the PC the
  probe ran on. Its console is set to UTF-8 now, before it starts.
- After each program it sets the title back, to the path of ours that started it.

ConPTY
------

What's known, and from where:

- There are two. Windows' own is as old as Windows, and draws a screen of what
  programs write, then sends that. The
  [new one](https://devblogs.microsoft.com/commandline/windows-terminal-preview-1-22-release/),
  of 2024, translates what they do as they do it.
- The new one can be [shipped with an app](https://www.nuget.org/packages/Microsoft.Windows.Console.ConPTY):
  a DLL, and `OpenConsole.exe`, 1.2 MB. Its license is MIT's.
- Others who did say that it
  [sends nothing on a resize](https://github.com/openwong2kim/wmux/issues/1965),
  where the old one draws the screen again; and that it asks the terminal what it
  is as it starts, and waits 3 s for an answer.
- A program can't be started in one with a pipe as stderr. So a helper of ours is
  (`inside` in the probe), which opens the console by name, and starts the shell
  with that and the pipe. It's in the console, so it can ask its modes, and what
  runs there, which nobody outside can.

What the probe found, on Windows 11 (build 26300), with 5.1 and cmd; that PC had no
PowerShell 7:

| | Windows' own | The new one (1.25) |
|---|---|---|
| Our markers | overtake the output before them | in order |
| A line of 200 columns | broken at the screen's edge | whole |
| 120 lines, on a screen of 30 | all there | all there |
| A resize | the whole screen again, with earlier commands' output | nothing |
| `cls` | 30 lines erased one by one | the usual three sequences |

So Windows' own won't do: output that comes after its command's end can't be told
from the next one's. The new one will, and has to be shipped.

With either, stderr comes apart, from PowerShell, cmd and the programs they run;
^C, typed, ends a command and leaves the shell; and a program that reads keys
(`pause`, `choice`) can be told by the console's modes.

On Windows itself
-----------------

`internal/conpty` is the console's terminal, in place of a pty, and `internal/shell`
has what's each system's in files of its own: `terminal_unix.go`, `terminal_windows.go`.
What's different there:

- **The cursor.** The new ConPTY asks where it is before much of what it writes,
  waits for the answer, and then moves it there. So `internal/conpty` follows the
  cursor on the console's own screen (`follower.go`), to answer, and leaves out moves
  to where it is already.
- **What's left on its screen.** It keeps one of its own, and a program that uses the
  console's old calls has it draw from that, so earlier commands' output would come
  again. It's cleared before each command. Anything else it draws by itself is left out:
5.1's progress bar, and `color`.
- **The keeper** is a program of ours in the shell's console, as nobody outside can see
  in. It starts the shell, and says what modes the console has, which programs run, and
  whether one waits for a line.
- **Waiting for a line.** `set /p` and `Read-Host` have the modes there are anyway. What
  tells is the last system call of the program's threads
  ([`NtQueryInformationThread`](https://learn.microsoft.com/en-us/windows/win32/api/winternl/nf-winternl-ntqueryinformationthread),
  which Windows may change): one that's asking the console for something, and hasn't
  been answered.
- **Stop**, for what takes no notice of ^C, ends the command's programs. There's no ^Z.
- **Requests** come by a named pipe, as a process there is only given three files. Git's
  bash can't open one, and has its own way (below).
- **Folders** have slashes wherever the client sees them, `C:/Windows`. Windows and
  PowerShell take those, and the client needn't know which system it is.

In the app, `Windows` is a host, beside WSL's distributions; or where shells run, if
there are none, or with `-wsl=false`. A session is a process with a socket, as on Linux,
in `%LocalAppData%\raggedy-console\sessions`.

Its program is `console.com`, which is the console again, but built as a console program.
Windows never gives a console to one that's built as a windowed program, as `console.exe`
is, and the keeper, the pager and the browser have to be in the shell's. (Visual Studio
has a `devenv.com` beside `devenv.exe` for the same reason.) It's 13 MB, without Wails.

### Git's bash

The bash that comes with Git for Windows is a whole Unix's, on the MSYS2 runtime, and so
`server.bash` runs there nearly as it is. It passes the tests that bash does on Linux, but
for eight that Windows makes different (`/dev/cons0` for `/dev/pts/0`, `echo.exe` beside
`echo`). ^C, Stop, the pager, and programs of Windows' own work too. What it took:

- **Its files.** The runtime takes three from a program of Windows', and has no `/dev/tty`
  unless one of them is the console. So stdin is one pipe, for requests and responses
  both, and stdout the console; then a first bash puts each in its place, and runs the
  one that serves.
- **The terminal's modes.** The runtime edits lines and echoes by itself, and has Windows
  send it keys. Only its own programs can ask it about that, so the keeper runs one:
  `termios.pl`, as Git comes with perl, and with no `stty` but by starting one each time.
- **Folders** are `/c/Users` there, and `C:/Users` to the client (`pwd -W`).
- **Which bash.** The one on the PATH may be WSL's. Git says in the registry where it is.

A session is ready in about a second. Not as on Linux:

- Lines typed that no program read are lost, and don't come back to the prompt.
- A key that `read -n1` takes is shown as output.
- It isn't known whether a program of MSYS2's waits for a line.

MSYS2 itself and Cygwin, with zsh and fish, have the same runtime, so the same way should do
for them. That hasn't been tried.

Not done:

- cmd.
- The status commands a user adds need `sh`.
- Opening a path that a program printed with backslashes: they aren't links yet.

The tests run on GitHub's Windows, when asked to (`cmd/conptyprobe/test.sh`), which also
opens the app there, and takes pictures of it. They use the user's own startup files and
history, so they're not for a PC that's someone's.

cmd
---

Not hopeless, by the probe. `echo`, `cd`, `set`, `for`, pipes, `%ERRORLEVEL%`, ^C and
stderr all work, with the new ConPTY, sending it commands either way:

- **From a pipe**, with each command in parentheses, its stdin set back to the
  console. Commands run, but one with a parenthesis of its own (`echo a)`,
  `if 1==1 (`) does nothing, and says nothing; `choice` and `timeout` are denied
  the console; and it reads the line in the old code page.
- **Typed at its prompt.** All of those work, but for the open parenthesis, which
  has it ask for more, until ^C. The line that says how a command ended was typed
  too soon, though, and `set /p` read it. It would have to wait for the prompt,
  which can have a marker in it. What's typed is echoed, and has to be taken out.

`exit /b` ends it, as it does at its prompt. Typed is the one to build, if any: with
completion of files all our own. After PowerShell.
