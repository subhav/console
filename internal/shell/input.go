package shell

import (
	"golang.org/x/sys/unix"
)

// foreground returns the pty's foreground process group, or 0 if it's the shell's.
func (s *Shell) foreground() (int, bool) {
	pgid, err := unix.IoctlGetInt(s.ptyFd, unix.TIOCGPGRP)
	if err != nil || pgid <= 0 {
		return 0, false
	}
	if pgid == s.cmd.Process.Pid {
		return 0, true
	}
	return pgid, true
}
