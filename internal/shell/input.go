package shell

import (
	"io"

	"github.com/raggedy/console/internal/termios"
	"golang.org/x/sys/unix"
)

// Interrupt sends ^C to command id, as if typed at its terminal. Like Input,
// it does nothing until the command has started.
func (s *Shell) Interrupt(id int) error {
	err := s.interrupt(id)
	if err == ErrNotStarted || err == ErrNotRunning {
		return nil
	}
	return err
}

// interrupt is ^C to command id: SIGINT to its terminal's foreground job, as
// the terminal would send, or with signals off (a program reading keys), the
// key itself. Like Input, only once the command has started.
func (s *Shell) interrupt(id int) error {
	if err := s.checkStarted(id); err != nil {
		return err
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	tio, err := termios.Get(s.ptyFd)
	if err == nil && tio.Lflag&unix.ISIG != 0 && tio.Lflag&unix.EXTPROC != 0 {
		return signalForeground(s.ptyFd, unix.SIGINT)
	}
	_, err = io.WriteString(s.ptmx, "\x03")
	return err
}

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
