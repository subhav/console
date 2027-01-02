PowerShell, and shells on Windows
=================================

An experiment, on a branch of its own: whether the console can run PowerShell,
and then, whether it can run on Windows itself, with no WSL or ssh. Both work, by
tests on Windows Server 2022 and 2025, with PowerShell 7 and 5.1, and Git's bash, and
mostly with the shells of MSYS2 and Cygwin. cmd could, and isn't built.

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

Windows' answer to a pty. We had it, and don't now: a shell's console is our own.

- There are two. Windows' own draws a screen of what programs write, and sends that: our markers
  overtake the output before them, long lines are broken at the screen's edge, and a resize sends
  the whole screen again. So it won't do.
- The [new one](https://www.nuget.org/packages/Microsoft.Windows.Console.ConPTY), of 2024, keeps
  what programs write in order. But it has to be shipped: a DLL, and an `OpenConsole.exe` that runs
  for each shell. It asks where the cursor is before much of what it writes, draws what it has on a
  screen of its own again, and echoes what's typed, all to be left out. And it doesn't say what modes
  the console has, or what runs there, so a program of ours had to be in there too.

On Windows itself
-----------------

`internal/terminal` opens a console there, where on Unix it's a pty, and `internal/shell` has how
the shell gets its requests, and which shells there are, in files of its own for each system:
`channel_windows.go`. What's different there:

- **Stop**, for what takes no notice of ^C, ends the command's programs. There's no ^Z.
- **Requests** come by a named pipe, as a process there is only given three files. A shell
  on MSYS2's runtime can't open one, and has its own way (below).
- **Folders** have slashes wherever the client sees them, `C:/Windows`. Windows and
  PowerShell take those, and the client needn't know which system it is.

In the app, shells run on Windows unless it's asked for another host, as on Linux and macOS:
it's this computer, which has no name. WSL's distributions are hosts beside it, as those over ssh
are, whichever is the default (`Config.host`). A session is a process with a socket, as on Linux,
in `%LocalAppData%\raggedy-console\sessions`.

Its program is `console.com`, which is the console again, but built as a console program.
Windows never gives a console to one that's built as a windowed program, as `console.exe`
is, and the pager and the browser have to be in the shell's. (Visual Studio
has a `devenv.com` beside `devenv.exe` for the same reason.) It's 13 MB, without Wails.

### Git's bash, and the shells of MSYS2 and Cygwin

Git for Windows comes with a bash, on the runtime of MSYS2, which is Cygwin's with changes:
a library that gives programs a Unix's files, terminals, jobs and signals on top of
Windows'. The code for that, Cygwin's too, is in `internal/terminal/msys`. Its shells
are driven as on Linux, by the same scripts. What it took:

- **Its files.** The runtime takes three from a program of Windows', and has no `/dev/tty`
  unless one of them is the console. So stdin is one pipe, for requests and responses
  both, and stdout the console; then a first bash puts each in its place, and runs the
  one that serves. That's all bash needs. zsh and fish open theirs again, as `/dev/fd/3`,
  which the runtime can't do with a pipe of Windows', so there's a `cat` between for each.
- **The terminal's modes.** The runtime edits lines and echoes by itself, and has Windows
  send it keys. Only its own programs can ask it about that, so we start a `sh` of the
  same installation there, which waits, and runs `stty`. That takes 4 to 30 ms; started by a
  program of Windows', `stty` takes 95. While a command runs it's asked a tenth of the time
  at most. (It was perl, which takes none, but only Git comes with that.)
- **Folders** are `/c/Users` there, `/cygdrive/c/Users` in Cygwin, and `C:/Users` to the
  client. Those of the installation itself, such as `/home`, are for its `cygpath` to say.
- **Which one.** The bash on the PATH may be WSL's. Git and Cygwin say in the registry where
  they are. MSYS2 is looked for in `C:\msys64`. By name, a shell is the first of those
  that's there, in that order; another goes by its path.
- **^C.** For a program of Windows', the runtime has the console make an event of the key, for all
  in it. Otherwise nothing may see to it until a program reads the terminal, so that
  `sh` sends the signal: to the last job the command started, or if there's none, to the shell. It
  can't always: Cygwin's `kill` ends a program of Windows' that would have seen to ^C itself, as Python does.
- **After ^C** a shell drops the rest of the line if its program ended by it. For Windows' programs
  the runtime goes by the time: one that ends with 0, and takes more than 0.1 or 0.2 s to, as PowerShell may,
  counts as having ended by itself, and the line goes on. That's so in any terminal.

A session is ready in about a second. Not as on Linux:

- Lines typed that no program read are lost, and don't come back to the prompt.
- A key that `read -n1` takes is shown as output.
- It isn't known whether a program of the runtime's waits for a line.

Git's bash passes the tests that bash does on Linux, but for eight that Windows makes
different (`/dev/tty` for `/dev/pts/0`, `echo.exe` beside `echo`). The others are less sure:

- bash, on either: ^C to a program that reads keys isn't always what it asked for, the key or
  the signal.
- zsh: `read -s` leaves the terminal echoing on MSYS2, so the console doesn't know it's a
  password, and shows it. Completion sometimes doesn't come. On Cygwin, ^C
  stops a program, but while zsh itself is at work, as in a loop or a `read`, it ends the
  shell.
- fish, on MSYS2: ^C at a `read` doesn't end it, and a config that runs fish again doesn't
  start. Cygwin's fish isn't tested: the config it comes with ends every other fish of the
  user's as it starts.

A console of our own
--------------------

`internal/terminal/conhost` is the console that shells run in. A console's programs ask things of it by
a driver that's part of Windows, `\Device\ConDrv`, which hands each request to whoever made the
console: conhost.exe as a rule, and here the session itself. That's for anyone to do, without being an
administrator, though Microsoft documents none of it: what we know is from
[its source](https://github.com/microsoft/terminal).

All that we take to be so of Windows is in two files that do nothing by themselves:
`condrv.go`, of the driver and what programs ask by it, and `consolecontrol_windows.go`, of ^C and
windows. They have Microsoft's names, and where to look them up, and a test has the layouts.

What we have by it:

- Who waits to read is known, and whether for a line or a key, as they've asked and we haven't
  answered.
- Its modes and its programs are ours to look at.
- What programs write comes as they wrote it. But MSYS2's programs echo by themselves, and that's
  left out.
- What's typed and not read is ours to take back.

What took finding out:

- **A window.** It has one that's never shown: MSYS2's programs take a console without one for
  none, and Windows signals ^C by it.
- **^C** is a call of user32's that isn't documented, `ConsoleControl`, for each program; and those
  that wait for a line are told that it ended.
- **Who has gone.** The driver says when a program goes, in turn with what others ask. So to
  know who's there, we ask it something ourselves first, and have seen all before that once it's
  answered.
- **Halves.** A character that UTF-16 has in two halves is four keys: both go down, then both up. Cygwin's
  runtime has the second follow the first at once.
- **Dropping what's typed.** Cygwin's runtime looks for input and then reads it, with its other
  programs waiting meanwhile. If all of it's dropped in between, that waits for good. So a
  key's going up is left.
- **MSYS2's modes.** As one of its programs ends, `stty` too, the console has Windows' own modes
  for a moment. Unless a program waits for a line then, those aren't to be believed.

What it doesn't have is a screen. It knows where the cursor is, and makes what programs do by the
console's old calls into sequences where output that's lines can have them: colors, going along a
line, clearing. It says it did the rest, as the boxes that 5.1's progress draws. Reading the
screen back gives blanks. Full-screen programs that use sequences pass through, and those that use
the old calls don't work.

Not done:

- cmd.
- The status commands a user adds need `sh`.
- Agents start, by `cmd`, which finds them on the `%PATH%`. Their tests pass with one that's a
  script; Claude's own hasn't been tried there, nor the phone's page, nor the sidebar.
- Opening a path that a program printed with backslashes: they aren't links yet.

The tests run on GitHub's Windows, when asked to (`cmd/conptyprobe/test.sh`), which also
opens the app there, and takes pictures of it. They use the user's own startup files and
history, so they're not for a PC that's someone's.

cmd
---

Not hopeless, by what was tried. `echo`, `cd`, `set`, `for`, pipes, `%ERRORLEVEL%`, ^C and
stderr all work, sending it commands either way:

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
