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

var (
	ErrNotStarted = errors.New("the command hasn't started")
	ErrNotRunning = errors.New("the command isn't running")
)

// Input writes to command id's terminal as if typed. "\x04" at the start of
// a line is EOF. Commands share the session's terminal, so only the running
// command has one.
//
// It fails until the shell has started the command: input that reaches the
// terminal while the shell is still reading the request could interrupt
// that read (^C) or end up as stdin of the wrong command.
func (s *Session) Input(id int, data string) error {
	s.mu.Lock()
	running, started := s.running, s.started
	s.mu.Unlock()
	if id == 0 || id != running {
		return ErrNotRunning
	}
	if started != id {
		return ErrNotStarted
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	if now, ok := s.toLineEditor(id, data); ok {
		data = now
	} else if tio, err := termios.Get(s.ptyFd); err == nil && tio.Lflag&unix.EXTPROC != 0 {
		// The terminal doesn't echo: we do, as stdin, where it's typed.
		if e := echoOf(data, tio); e != "" {
			s.emit(Event{Kind: Output, ID: id, Stream: "stdin", Data: e})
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

// Stop ends command id, if it's running, escalating until it has finished: the
// foreground process group gets SIGINT, then SIGTERM after a second, then
// SIGKILL after another. Each new group the command starts (as in "a; b") is
// stopped the same way, and SIGINT, unlike the others, also makes bash abandon
// the rest of a list or loop. While bash itself is in the foreground (a
// builtin or function), it gets ^C, since signalling bash's own group would
// end the session.
//
// Unlike Interrupt, the signals don't go through the terminal, so they work
// on programs that read keys themselves.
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
	ladder := []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL}
	var target int     // group being stopped
	var rung int       // next signal in the ladder for target
	var next time.Time // when to send it
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		s.mu.Lock()
		running, started := s.running, s.started
		if running != id {
			s.halting = 0
		}
		s.mu.Unlock()
		if running != id {
			return
		}
		if started == id {
			if pgid, ok := s.foreground(); ok && time.Now().After(next) {
				if pgid != target {
					target, rung = pgid, 0
				}
				if pgid == 0 && (rung == 0 || s.driver.jobControl()) {
					s.interrupt(id)
					rung = 1
				} else if pgid == 0 && rung < len(ladder) {
					// The command shares the shell's group.
					for _, pid := range sessionPIDs(s.shell.Process.Pid) {
						if pid != s.shell.Process.Pid {
							syscall.Kill(pid, ladder[rung])
						}
					}
					rung++
				} else if rung < len(ladder) {
					syscall.Kill(-pgid, ladder[rung])
					rung++
				}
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
