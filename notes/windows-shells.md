PowerShell, and shells on Windows
=================================

An experiment, on a branch of its own: whether the console can run PowerShell,
and then, whether it can run on Windows itself, with no WSL or ssh. The first
works, on Linux. The second waits for what `cmd/conptyprobe` finds.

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

A session starts in 0.6 s here (bash's takes a few hundredths), a command takes
8 ms more than what it does, completion 0.1 s the first time and then 13 ms.

Not as it should be:

- .NET asks where the cursor is, and we always say at the start of the last line.
  So progress bars leave a line for each step, and what's typed to `Read-Host`
  shows on lines of its own.
- There's no job control, as with Oils: no ^Z, and no name for what runs.
- A command waits for a completion that's still being worked out; fish's is
  interrupted.
- What's typed is colored as sh's language is.
- Objects are shown as text.

### 5.1

The one that comes with Windows, and no newer one will. `server.ps1` uses nothing
newer, by PSScriptAnalyzer's rules for 5.1 (but for `TabExpansion2`, which those
don't list, as it's a function). It's loaded as text, since Windows doesn't let
script files run until told to. It hasn't been run there. What may differ: how it
encodes what programs write, its progress bar, which it draws at the top of the
screen, and how long it takes to start.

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

What isn't, which the probe asks of both, with 5.1, 7 and cmd:

- Do our markers come through, in order with the output around them?
- Is a long line sent whole, or broken where the screen ends? Are 120 lines of
  output all there, on a screen of 30?
- Does a resize send anything, as a command runs, or between two?
- Do PowerShell and cmd pass stderr's pipe on to programs?
- Can it be told that a program waits for input? The system call each thread
  waits in can be asked for, but whether that tells a console's read from
  others is to be seen.

It's run from WSL, and takes a few minutes:

    cmd/conptyprobe/run.sh

In Wine the probe itself works, but that has a ConPTY and a cmd of its own, which
say nothing of Windows'.

If the new one's output is clean, what's left is a port: `internal/shell` is
written for Unix's ptys, signals and process groups. If it isn't, this stops
there, and PowerShell is for other systems.

cmd
---

Not ruled out. It has no hooks, nor has a plain `sh`, for which it was enough to
send the command, and then a line that says how it ended. The probe tries that two
ways: with the lines from a pipe, and each command's stdin set back to the console;
and with them typed at its prompt. What would rule it out is ^C, or a command with
an open parenthesis, leaving it where it can't be asked anything.
