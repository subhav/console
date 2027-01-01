package shell

import (
	"errors"
	"io"
	"time"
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
	if s.toLineEditor(id, data) {
		return s.typeQueued(id)
	}
	return s.typeKeys(id, data)
}

// typeText writes text of our own to the terminal, as if typed there.
func (s *Shell) typeText(text string) {
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	io.WriteString(&s.terminal, text)
}

// Interrupt sends ^C to command id, as if typed at its terminal. Like Input,
// it does nothing until the command has started. It closes the command's
// pager, if it's paging, so output held for it stops holding it up.
func (s *Shell) Interrupt(id int) error {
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
func (s *Shell) interrupt(id int) error {
	if err := s.checkStarted(id); err != nil {
		return err
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	s.mu.Lock()
	s.editor.queue = nil // as a terminal drops what's typed ahead
	s.mu.Unlock()
	return s.typeInterrupt()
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
	return s.terminal.suspend()
}

// Stop ends command id, if it's running, escalating until it has finished: the
// foreground process group gets SIGINT, then SIGTERM after a second, then
// SIGKILL after another. Each new group the command starts (as in "a; b") is
// stopped the same way, and SIGINT, unlike the others, also makes the shell
// abandon the rest of a list or loop. While the shell itself is in the
// foreground (a builtin or function), it gets only ^C, as the others could end
// the shell.
//
// Unlike Interrupt's, the signals are sent whatever the terminal's modes are,
// so they work on programs that take ^C as a key.
func (s *Shell) Stop(id int) {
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

func (s *Shell) halt(id int) {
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

// Resize sets the pty size, which signals SIGWINCH to the foreground job.
func (s *Shell) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return errors.New("invalid size")
	}
	s.mu.Lock()
	s.rows = int(rows)
	s.mu.Unlock()
	return s.terminal.setSize(cols, rows)
}
