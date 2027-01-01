# System versions

What the console was tried on in December 2026, and what's known only from
reading. None of it is a promise.

## Linux

The Go tests ran in containers of these, and the whole way over ssh in most:
Ubuntu 14.04 to 26.04, Debian 8 to 13 (not 11), CentOS 7, Rocky Linux 8 to 10,
Amazon Linux 2 and 2023, Fedora 30 and 43, openSUSE Leap 42.3 and 15.6, Alpine
3.12 and the latest, and Arch. A container has its distribution's programs but
this machine's kernel (6.18), so no old kernel was tried.

- **Shells:** bash 4.2, zsh 5.1 and fish 3.1, or later. An older zsh or fish
  says so and ends; the host's bash still works, with `-shell bash`.
- **Kernel:** 3.2 or later, which is Go's own need, so not RHEL 6.
- **C library:** any, or none, if built with `CGO_ENABLED=0`. Otherwise it's the
  build machine's or later.
- **The native window** opens where WebKitGTK 6.0 is: tried on Ubuntu 22.04,
  24.04 and 26.04, Debian 12 and 13, Fedora 43 and Arch, under Xvfb. Ubuntu
  20.04 and Rocky Linux 9 don't have it, and get a browser's.

What older or other systems do differently, that the code allows for:

- Older dash (Ubuntu 20.04's) and BusyBox (Alpine 3.12's) ignore `-n` with `-c`:
  they'd run a command rather than check it. They're given it on stdin.
- fish has `commandline --is-valid` only in later versions than 3.3, and up to 3.3
  reads a backslash in a regex's replacement otherwise.
- bash 5.3's `compgen -f` expands a variable a path starts with, and keeps it in
  what it answers.
- readline 6 doesn't know a paste's keys; 8.0 and 8.1 answer an inputrc's
  version test with its opposite, but not Ubuntu's 8.1.
- openSUSE's `/etc/profile` runs `stty sane`, which clears `EXTPROC`. It, and
  Alpine's, also set `PAGER=less`, which stays, as if the user had. For the
  console's, in `~/.bash_profile`:
  `case $GIT_PAGER in */console-pager*) export PAGER=$GIT_PAGER ;; esac`

Not the console's: zsh 5.9.3's `read -s` leaves echo on, in any terminal.

## Windows

By reading only, but for the Windows 11 it's used on. Go and WebView2 need
Windows 10 or later. There, Mica (Windows 11 22H2) and Segoe UI Variable have
fallbacks. Windows 10's own `wsl.exe` may have no `--cd`, so it isn't used.

## macOS

Tried on 15 and 26, on GitHub's machines (see [window.md](window.md)); older
ones by reading only. What's less there: whether a program waits for a line is
a guess, and Tab completes nothing in one that reads them with readline or
libedit, which only Linux tells us of (`readline.InUse`). `cat`, suspended and
then resumed by `fg`, says "Interrupted system call" and ends, as it does in
any terminal there.

Go 1.26 needs macOS 12, and 1.27 needs 13. The version of Go
also decides which look the app has on macOS 26: see [window.md](window.md). An app's web
view is the WebKit that came with the system, even with a later Safari installed: on 15.8 with
Safari 27.2, it's 18.6's. 13 and 14 are older than the [baseline](window.md). The page needs
`light-dark()`, which came with Safari 17.5, so 13 is too old for the window. 14 couldn't be tried, as GitHub has no machine with it
any more, but WebKitGTK 2.44 could, from just before its last WebKit: what was tried in it works. Menus that
the page draws open at the left of the bar, which in a Mac's window are the system's, and a row of too many tabs has a scrollbar.
