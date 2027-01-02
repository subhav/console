# Our own console host, for Windows

On Windows a terminal doesn't get what programs write. Programs ask Windows' console driver for
things, and it passes each request to a **host**: Windows' `conhost.exe`, or the
`OpenConsole.exe` that ConPTY starts, which tells us of it in escape sequences. Here we'd be the
host ourselves.

It was built in a night's work, on `claude/console-host`, beside ConPTY at first. Since then ConPTY is
taken out there: some of the code was only for having two, and ConPTY has to be shipped. What's
below is from when there were both.

## How it came out

**Tests**, on GitHub's Windows Server 2022 and 2025: all 217 that run a shell pass with our host, on both.
With ConPTY all pass on 2022, and on 2025 all but the flaky one below.

**Speed** is about ConPTY's, once an answer goes along with asking for the next request. Before that it
was half again to nearly twice as slow.

**What it has over ConPTY:** who waits to read is known, and not guessed; what's typed and unread can be taken
back; nothing ConPTY draws has to be left out again; and no second program of ours for each shell.

**What it doesn't have:** a screen to read back, or to draw on by the old calls; and what it stands
on, Microsoft doesn't document. That's all in `condrv.go` and `consolecontrol_windows.go`.

**Where it is:** all in `internal/terminal`, which opens one: a pty, or on Windows a console. What's
under it there is `conhost`, the host, and `msys`, the installation that Git's bash is on.
Taking ConPTY out took 1,800 lines with it, on balance, with `conpty.dll` and `OpenConsole.exe` (1.2 MB).

**The shell package** has one interface, of 15 methods, and `Shell` doesn't ask which kind it has.
It went from 4,520 lines to 4,190 on `prototype`'s side, and the pty is tested with no shell. That's four
commits on top of `prototype`, to `4654676`, with nothing of Windows in them.

**^C in Git's bash** seemed flaky: a program of Windows' ended, and at times the line went on. It's the
runtime's own rule, and so in any terminal: a program that takes over 0.1 or 0.2 s to end, and ends with 0,
as PowerShell may, isn't taken to have ended by ^C.

**A test run hung**, once: on Server 2025 it went past its own time limit and left no log, so why isn't
known. That was with a version between two others that didn't.

**Not tried:** the app's own window with it, on a real computer; full-screen programs; double-byte code pages.

## Later, if it's wanted

**Full-screen programs by the old calls**, such as Far Manager. One that makes a screen of its own
(`CreateConsoleScreenBuffer`) already has it told as the alternate screen, as on Linux, so xterm.js takes
over. What it then draws by `WriteConsoleOutput`, a rectangle of characters and colors, is left out: it
could be made into sequences, row by row, with nothing kept. Setting colors alone, and reading the screen
back, would need a copy of the screen. A program that draws over the main screen isn't for us, as on Linux.

**PowerShell's progress**, which `Invoke-WebRequest` and others show. We have a footer for apt's, but
5.1's is a box drawn over the top of the screen, and best not read back from that. `Write-Progress` has records, of what's done and how
much of it. Whether our script can get those of cmdlets, as they run, is the thing to try first.

## What was tried

`cmd/conhostprobe`, on `claude/console-host`: a host of about 830 lines of Go, with a log of
each request. 24 small tries ran on Windows Server 2022 and 2025, and on Windows 11 as an
ordinary user: `cmd`, PowerShell 5.1 and 7, Git's bash, Python, `choice`, `timeout`.
The protocol is from [microsoft/terminal](https://github.com/microsoft/terminal), which is under
the MIT license.

| | |
| --- | --- |
| Who's there | Each program says so as it starts and ends, and each write says whose it is |
| A read | It waits at the host, with the program and the mode. That's for `cmd`, PowerShell and Python |
| stderr | The same as stdout, unless the shell opens one of its own for it. What the shell runs then has that too |
| ^C | It works, by a call of Windows' that isn't documented, and that its own host uses. In a mode without signals it's a key |
| Git's bash, and what it runs | They look for input every 45 ms, whether they read or not. So a read can't be seen, and `stty` still has to be asked for their modes |
| `timeout` | It looks for a key every 100 ms, in a mode for keys: that can be seen |
| `choice` | It waits with no request at all, as a program in `poll` does on Linux |

Programs check the details. Python wouldn't start while a call meant for input worked on an
output handle; Git's bash was silent until the console had a window, if a hidden one.

**Not tried:** much output, full-screen programs, a resize.

**What a program loses** if we answer less than it wants is the question for each request. On
Linux we already say less. Moves within a line, as `timeout`'s countdown makes, we can show; it
asks where the cursor is and goes back there, so what we say has to be right. Drawing elsewhere on
the screen is for full-screen programs, and comes later, if at all.

## The shell package comes first

A third kind of terminal is where this could go wrong. Done well, the Unix side is cleaner for
it, and worth having if nothing comes of the host. Done poorly, there are three of everything.

**How it is.** `internal/shell` has a file for each system, chosen as it's built, and 28 names
that are in both. Fifteen are methods of `Shell`, so the line between the systems goes through
the middle of it. They share few structs, but:

- **The same decisions are made twice.** `typeKeys` shows what's typed, remembers it as the
  program's history, and writes it, on each system. So do `haltGroup`, `foreground` and `modeNow`
  have a part that's the system's, and a part that isn't.
- **Nothing says what a terminal has to do.** One learns it from the two files, or the
  compiler.
- **What was seen of a terminal has three shapes**: `Mode` and `Job`; the keeper's `sight`; and
  `stty`'s.
- **One system's ways show in the other.** On Windows, `/dev/null` is opened twice only to stand for
  pipes by which bash is started. `Shell` has to tell ConPTY which lines it typed, and then to forget
  them, as ConPTY echoes.

**How it could be.** `Shell` says what it needs of a terminal, in one interface, and each kind is a
package that knows nothing of shells:

```
internal/shell      the shell, its drivers, and the interface
internal/pty        Linux and macOS
internal/conpty     Windows, as now, with its keeper
internal/conhost    Windows, ours
```

```go
// terminal is the one a shell and its commands run in.
type terminal interface {
	io.ReadWriteCloser // what programs write, and keys as they are
	Resize(cols, rows uint16) error
	Start(cmd *exec.Cmd) (*os.Process, error) // the shell
	Look() State                              // what runs, and how it reads
	Type(text string) (Typed, error)          // as its modes have it
	Interrupt() error
	Suspend() error
	Save()                  // the modes that each command starts with
	Reset() (unread string) // to those, between commands
	End(program int, how Ending) error
	Hangup()
}
```

It's a sketch, and the names may change. What matters:

- **`State` is the one shape** for what was seen: the program in front, whether it reads lines,
  echoes, is waiting, or edits lines itself. Flags of termios or the console stay inside. It takes
  the place of `sight`, and `Mode` and `Job` are made from it in one place.
- **`Typed` is what came of typing**: what to show, which lines a program will read, or that it
  was a signal. `Shell` then does the rest, once: shows it, remembers it, and has the driver
  interrupt.
- **Ending a command** has its steps in `Shell`, and only the signal, or the kill, in the terminal.

**What isn't the terminal's**, and would spoil it:

- How requests and responses reach the shell: fds on Unix, named pipes on Windows.
- Git's bash, which touches three things: how it's started, its names for folders, and its modes.
  Only the last is a terminal's.
- What to know of a process (its name, its environment, the others in its session).
- What differs in a driver: fish's own ^C, the modes fish leaves, and PowerShell's on Linux.

**How to tell that it's done well**

- No file in `internal/shell` has termios, a signal, or a console mode in it, but for starting the
  shell.
- No struct is there twice, or in two packages with the same fields.
- What's the terminal's is tested with no shell.
- `internal/shell` is no longer for it.

If the interface goes past some fifteen methods, or `Shell` has to ask which kind it has, it's
the wrong line, and the work stops there.

Other packages needn't change. `cmd/console/server` and `host` have a few functions for each
system, and no types; the app's are for windows, and apart already.

## A night's work, in order

On `claude/console-host`. Each step is its own commits, and is of use without the next.

1. **Speed**, as it could end this: much output through the probe, by ConPTY, and by a pty.
2. **The interface, with Unix behind it.** Nothing may change for anyone: the Go and end-to-end tests
   pass as they are. This could go on `prototype` by itself.
3. **ConPTY and its keeper behind it.** The Windows tests pass as now (442, on both versions).
4. **Our host behind it**, chosen as a session starts by an environment variable. ^C and input
   first, as that's what's gained. Then output, with the code that now follows ConPTY's cursor.
5. **The same Windows tests with each.** Then what to compare: tests passed, speed, lines added, and
   what could go: `conpty.dll`, `OpenConsole.exe`, and the reading of threads to guess at a read.

**It stops early** if one shell needs handling of its own in the host; if the output is much slower
than ConPTY's; or at the wrong line, above.

**Not in it:** full-screen programs, taking ConPTY away (done since), splitting the two programs, new names.
