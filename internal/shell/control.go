package shell

import (
	"bufio"
	"io"
	"os"
	"slices"
	"strconv"

	"github.com/raggedy/console/internal/termios"
	"golang.org/x/sys/unix"
)

func (s *Session) readControl(r io.Reader) {
	defer s.readers.Done()
	in := &responses{bufio.NewReader(r)}
	for {
		kind, err := in.field()
		if err != nil {
			return
		}
		switch kind {
		case "ready":
			dir, _ := in.field()
			s.driver.ready()
			s.mu.Lock()
			s.ready, s.early = true, nil
			s.mu.Unlock()
			s.emit(Event{Kind: Ready, Dir: dir})
		case "done":
			idStr, _ := in.field()
			codeStr, _ := in.field()
			dir, err := in.field()
			if err != nil {
				return
			}
			id, _ := strconv.Atoi(idStr)
			code, _ := strconv.Atoi(codeStr)
			// The shell doesn't read the terminal, so it's ours to reset
			// between commands.
			s.resetModes()
			s.signal(id, &pending{code: code, dir: dir})
		case "dir":
			dir, err := in.field()
			if err != nil {
				return
			}
			s.emit(Event{Kind: Dir, Dir: dir})
		case "vars":
			// Options.Vars's values, after ready, done and dir; reported
			// when they change.
			values := make([]string, len(s.vars))
			for i := range values {
				if values[i], err = in.field(); err != nil {
					return
				}
			}
			if s.values == nil || !slices.Equal(values, s.values) {
				s.values = values
				vars := make(map[string]string, len(values))
				for i, v := range values {
					vars[s.vars[i]] = v
				}
				s.emit(Event{Kind: Vars, Vars: vars})
			}
		default:
			if err := s.driver.control(kind, in); err != nil {
				return
			}
		}
	}
}

// typeKey types key at the terminal, for the shell itself: fish's line
// editor reads one to serve (see fishDriver.control).
func (s *Session) typeKey(key string) {
	s.ptyMu.Lock()
	s.ptmx.WriteString(key)
	s.ptyMu.Unlock()
}

// saveModes records the terminal's modes for resetModes.
func (s *Session) saveModes() {
	if tio, err := termios.Get(s.ptyFd); err == nil {
		s.mu.Lock()
		s.modes = tio
		s.mu.Unlock()
	}
}

// resetModes puts back the modes saveModes recorded, undoing whatever a
// command changed (stty raw, or a program that crashed in raw mode).
func (s *Session) resetModes() {
	s.mu.Lock()
	tio := s.modes
	s.mu.Unlock()
	if tio == nil {
		return
	}
	// By the terminal, not its master (see termios.Set).
	tty, err := os.OpenFile(s.ttyName, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return // no process has it anymore
	}
	defer tty.Close()
	termios.Set(int(tty.Fd()), tio)
}

// signal records one of the three "done" signals for a command, with the
// result if it came from the control channel, and emits Exit after the last.
func (s *Session) signal(id int, result *pending) {
	s.mu.Lock()
	p, ok := s.pending[id]
	if !ok {
		s.mu.Unlock()
		return
	}
	p.signals++
	if result != nil {
		p.code, p.dir = result.code, result.dir
	}
	if p.signals < 3 {
		s.mu.Unlock()
		return
	}
	delete(s.pending, id)
	if s.running == id {
		s.running = 0
	}
	s.mu.Unlock()
	s.emit(Event{Kind: Exit, ID: id, Code: p.code, Dir: p.dir})
	s.mu.Lock()
	later := s.historyLater
	s.historyLater = false
	s.mu.Unlock()
	if later {
		s.History()
	}
}
