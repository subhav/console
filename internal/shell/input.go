package shell

import (
	"errors"
	"io"

	"github.com/creack/pty"
	"github.com/raggedy/console/internal/termios"
	"golang.org/x/sys/unix"
)

// Input writes to command id's terminal as if typed. "\x04" at the start of
// a line is EOF. Commands share the shell's terminal, so only the running
// command has one, once the shell has started it (see checkStarted).
func (s *Shell) Input(id int, data string) error {
	if err := s.checkStarted(id); err != nil {
		return err
	}
	defer s.stir()
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	if tio, err := termios.Get(s.ptyFd); err == nil && tio.Lflag&unix.EXTPROC != 0 {
		if sig := signalOf(data, tio); sig != 0 {
			return s.signalKey(sig)
		}
		// The terminal doesn't echo: we do, as stdin, where it's typed.
		if e := echoOf(data, tio); e != "" {
			s.emit(Output{ID: id, Stream: "stdin", Data: e})
			s.mu.Lock()
			s.typed += data
			s.mu.Unlock()
		}
		data = mapInput(data, tio)
	}
	_, err := io.WriteString(s.ptmx, data)
	return err
}

// signalKey sends the running command's program the signal of a key typed to
// it, as the terminal would. Called with ptyMu held.
func (s *Shell) signalKey(sig unix.Signal) error {
	if pgid, _ := s.foreground(); pgid == 0 && sig != unix.SIGINT {
		return nil // the shell's own, which would stop or end it
	}
	return signalForeground(s.ptyFd, sig)
}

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

// Suspend stops command id's program, as ^Z typed at its terminal does: the
// command ends, and the shell has a job to go on with (fg, bg). It does
// nothing while the shell itself runs, in a builtin or function.
func (s *Shell) Suspend(id int) error {
	if s.checkStarted(id) != nil {
		return nil
	}
	if pgid, _ := s.foreground(); pgid == 0 {
		return nil
	}
	return signalForeground(s.ptyFd, unix.SIGTSTP)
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

// Resize sets the pty size, which signals SIGWINCH to the foreground job.
func (s *Shell) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return errors.New("invalid size")
	}
	return pty.Setsize(s.ptmx, &pty.Winsize{Cols: cols, Rows: rows})
}
