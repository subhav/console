package terminal

import (
	"time"

	"golang.org/x/sys/unix"
)

// signalForeground sends sig to the foreground job of the terminal
// whose pty master is fd. The terminal's own way loses output not yet read,
// so it's only for a job that's another user's (sudo's), which it reaches.
func signalForeground(fd int, sig unix.Signal) error {
	pgid, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil || pgid <= 0 { // no job: 0 would be our own group
		return err
	}
	if err := unix.Kill(-pgid, sig); err != unix.EPERM {
		return err
	}
	return unix.IoctlSetInt(fd, unix.TIOCSIG, int(sig))
}

// reading guesses whether a program is waiting to read the terminal, in
// canonical mode, which macOS doesn't say: it is if it's been quiet a while.
func (t *ptyTerminal) reading() bool {
	return time.Since(time.Unix(0, t.outputAt.Load())) >= 200*time.Millisecond
}
