package shell

import (
	"errors"
	"io"
	"strings"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/raggedy/console/internal/termios"
	"golang.org/x/sys/unix"
)

// Input writes to command id's terminal as if typed. "\x04" at the start of
// a line is EOF. Commands share the session's terminal, so only the running
// command has one, once the shell has started it (see checkStarted).
func (s *Session) Input(id int, data string) error {
	if err := s.checkStarted(id); err != nil {
		return err
	}
	defer s.stir()
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	if s.toLineEditor(id, data) {
		return s.typeQueued(id)
	}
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
		// Lines read by a program, as its history; not what's typed
		// unseen, like passwords.
		if end := strings.LastIndexByte(data, '\n'); end >= 0 && tio.Lflag&unix.ICANON != 0 && tio.Lflag&unix.ECHO != 0 {
			if pgid, _ := s.foreground(); pgid != 0 {
				for _, line := range strings.Split(data[:end], "\n") {
					remember(pgid, line)
				}
			}
		}
		data = mapInput(data, tio)
	}
	_, err := io.WriteString(s.ptmx, data)
	return err
}

// typeText writes text of our own to the terminal, as if typed there.
func (s *Session) typeText(text string) {
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	s.ptmx.WriteString(text)
}

// signalKey sends the running command's program the signal of a key typed to
// it, as the terminal would. Called with ptyMu held.
func (s *Session) signalKey(sig unix.Signal) error {
	if sig == unix.SIGINT {
		return s.driver.interrupt()
	}
	if pgid, _ := s.foreground(); pgid == 0 {
		return nil // the shell's own, which would stop or end the session
	}
	return signalForeground(s.ptyFd, sig)
}

// Interrupt sends ^C to command id, as if typed at its terminal. Like Input,
// it does nothing until the command has started. It closes the command's
// pager, if it's paging, so output held for it stops holding it up.
func (s *Session) Interrupt(id int) error {
	err := s.interrupt(id)
	if err == ErrNotStarted || err == ErrNotRunning {
		return nil
	}
	if err == nil {
		s.mu.Lock()
		s.closePager(id)
		s.mu.Unlock()
	}
	return err
}

// interrupt is ^C to command id: SIGINT to its terminal's foreground job, as
// the terminal would send, or with signals off (a program reading keys), the
// key itself. Like Input, only once the command has started.
func (s *Session) interrupt(id int) error {
	if err := s.checkStarted(id); err != nil {
		return err
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	s.mu.Lock()
	s.editor.queue = nil // as a terminal drops what's typed ahead
	s.mu.Unlock()
	tio, err := termios.Get(s.ptyFd)
	if err == nil && tio.Lflag&unix.ISIG != 0 && tio.Lflag&unix.EXTPROC != 0 {
		return s.driver.interrupt()
	}
	_, err = io.WriteString(s.ptmx, "\x03")
	return err
}

// Suspend stops command id's program, as ^Z typed at its terminal does: the
// command ends, and the shell has a job to go on with (fg, bg). It does
// nothing while the shell itself runs, in a builtin or function.
func (s *Session) Suspend(id int) error {
	if s.checkStarted(id) != nil {
		return nil
	}
	if pgid, _ := s.foreground(); pgid == 0 {
		return nil
	}
	return signalForeground(s.ptyFd, unix.SIGTSTP)
}

// Stop ends command id, if it's running, escalating until it has finished: the
// foreground process group gets SIGINT, then SIGTERM after a second, then
// SIGKILL after another. Each new group the command starts (as in "a; b") is
// stopped the same way, and SIGINT, unlike the others, also makes the shell
// abandon the rest of a list or loop. While the shell itself is in the
// foreground (a builtin or function), it gets only ^C, as the others could end
// the session.
//
// Unlike Interrupt's, the signals are sent whatever the terminal's modes are,
// so they work on programs that take ^C as a key.
func (s *Session) Stop(id int) {
	s.mu.Lock()
	if id == 0 || id != s.running || s.halting == id || s.closed {
		s.mu.Unlock()
		return
	}
	s.halting = id
	s.closePager(id)
	s.mu.Unlock()
	go s.halt(id)
}

func (s *Session) halt(id int) {
	const step = time.Second
	var target int     // group being stopped
	var rung int       // of the ladder, for target
	var next time.Time // when to go up one
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		s.mu.Lock()
		running := s.running == id
		if !running {
			s.halting = 0
		}
		s.mu.Unlock()
		if !running {
			return
		}
		if s.checkStarted(id) == nil && time.Now().After(next) {
			if pgid, ok := s.foreground(); ok {
				if pgid != target {
					target, rung = pgid, 0
				}
				s.haltGroup(id, pgid, rung)
				rung++
				next = time.Now().Add(step)
			}
		}
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
	}
}

// haltLadder are the signals that end a command, one after another.
var haltLadder = []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL}

// haltGroup sends process group pgid of command id, 0 if it's the shell's, the
// signal at rung of haltLadder, if there is one.
func (s *Session) haltGroup(id, pgid, rung int) {
	switch {
	case pgid == 0 && (rung == 0 || s.driver.jobControl()):
		s.interrupt(id)
	case rung >= len(haltLadder):
	case pgid == 0:
		// The command shares the shell's group.
		for _, pid := range sessionPIDs(s.shell.Process.Pid) {
			if pid != s.shell.Process.Pid {
				syscall.Kill(pid, haltLadder[rung])
			}
		}
	default:
		syscall.Kill(-pgid, haltLadder[rung])
	}
}

// foreground returns the pty's foreground process group, or 0 if it's the shell's.
func (s *Session) foreground() (int, bool) {
	pgid, err := unix.IoctlGetInt(s.ptyFd, unix.TIOCGPGRP)
	if err != nil || pgid <= 0 {
		return 0, false
	}
	if pgid == s.shell.Process.Pid {
		return 0, true
	}
	return pgid, true
}

// Resize sets the pty size, which signals SIGWINCH to the foreground job.
func (s *Session) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return errors.New("invalid size")
	}
	s.mu.Lock()
	s.rows = int(rows)
	s.mu.Unlock()
	return pty.Setsize(s.ptmx, &pty.Winsize{Cols: cols, Rows: rows})
}
