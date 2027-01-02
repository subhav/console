package shell

import (
	"errors"
	"io"
	"time"

	"github.com/raggedy/console/internal/terminal"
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
	in := s.terminal.Input(data)
	if in.Signal != 0 {
		return s.signalKey(in.Signal)
	}
	// The terminal doesn't echo: we do, as stdin, where it's typed.
	if in.Shown != "" {
		s.emit(Output{ID: id, Stream: "stdin", Data: in.Shown})
		s.mu.Lock()
		s.typed += in.Text
		s.mu.Unlock()
	}
	s.remember(in.Lines...)
	return s.terminal.Type(in)
}

// remember records lines as the history of the program in front, which reads
// them. Not what's typed unseen, like passwords.
func (s *Shell) remember(lines ...string) {
	if len(lines) == 0 {
		return
	}
	if at, err := s.terminal.Look(); err == nil && at.Front != 0 {
		for _, line := range lines {
			remember(at.Front, line)
		}
	}
}

// typeText writes text of our own to the terminal, as if typed there.
func (s *Shell) typeText(text string) {
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	io.WriteString(s.terminal, text)
}

// signalKey sends the running command's program the signal of a key typed to
// it, as the terminal would. Called with ptyMu held.
func (s *Shell) signalKey(sig terminal.Signal) error {
	if sig == terminal.Interrupt {
		return s.driver.interrupt()
	}
	if at, err := s.terminal.Look(); err != nil || at.Front == 0 {
		return err // the shell's own, which would stop or end it
	}
	return s.terminal.Signal(sig)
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
	if at, err := s.terminal.Look(); err == nil && at.Signals {
		return s.driver.interrupt()
	}
	_, err := io.WriteString(s.terminal, "\x03")
	return err
}

// Suspend stops command id's program, as ^Z typed at its terminal does: the
// command ends, and the shell has a job to go on with (fg, bg). It does
// nothing while the shell itself runs, in a builtin or function.
func (s *Shell) Suspend(id int) error {
	if s.checkStarted(id) != nil {
		return nil
	}
	if at, err := s.terminal.Look(); err != nil || at.Front == 0 {
		return nil
	}
	return s.terminal.Signal(terminal.Suspend)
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
			if at, err := s.terminal.Look(); err == nil {
				if at.Front != target {
					target, rung = at.Front, 0
				}
				s.haltGroup(id, target, rung)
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
var haltLadder = []terminal.Signal{terminal.Interrupt, terminal.Terminate, terminal.Kill}

// haltGroup sends process group pgid of command id, 0 if it's the shell's, the
// signal at rung of haltLadder, if there is one.
func (s *Shell) haltGroup(id, pgid, rung int) {
	switch {
	case pgid == 0 && (rung == 0 || s.driver.jobControl()):
		s.interrupt(id)
	case rung < len(haltLadder):
		s.terminal.Kill(pgid, haltLadder[rung]) // for 0, all that share the shell's group
	}
}

// Resize sets the terminal's size, which its programs are told of.
func (s *Shell) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return errors.New("invalid size")
	}
	if s.terminal == nil { // one that was never started, as in others' tests
		return errClosed
	}
	s.mu.Lock()
	s.rows = int(rows)
	s.mu.Unlock()
	return s.terminal.Resize(cols, rows)
}
