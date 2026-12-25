package shell

import (
	"bufio"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/raggedy/console/internal/termios"
	"golang.org/x/sys/unix"
)

// readControl handles the shell's responses, until it closes its end.
func (s *Session) readControl() {
	defer s.readers.Done()
	in := &responses{r: bufio.NewReader(s.respR)}
	for {
		kind := in.field()
		if in.err != nil {
			return
		}
		if e := s.control(kind, in); e != nil && in.err == nil {
			s.emit(e)
		}
	}
}

// control reads and handles a response, of kind. It returns the event that is,
// if it's one.
func (s *Session) control(kind string, in *responses) Event {
	switch kind {
	case "ready":
		dir := in.field()
		s.driver.ready()
		s.mu.Lock()
		s.ready, s.early = true, nil
		s.mu.Unlock()
		return Ready{Dir: dir}
	case "done":
		id, code, dir := in.number(), in.number(), in.field()
		if in.err != nil {
			return nil
		}
		// The shell doesn't read the terminal, so it's ours to reset
		// between commands.
		unread := s.takeUnread()
		s.resetModes()
		s.signal(id, &pending{code: code, dir: dir, unread: unread})
		return nil
	case "dir":
		return Dir{Dir: in.field()}
	case "vars": // after each of these
		e := Vars{Vars: map[string]string{}, Back: in.field() != "", Forward: in.field() != ""}
		for _, name := range s.vars {
			e.Vars[name] = in.field()
		}
		if reflect.DeepEqual(e, s.lastVars) {
			return nil
		}
		s.lastVars = e
		return e
	case "variables":
		var vars []Variable
		for fields := in.fields(); len(fields) >= 3; fields = fields[3:] {
			vars = append(vars, Variable{Name: fields[0], Value: fields[1], Exported: fields[2] != ""})
		}
		return Variables{Variables: sorted(vars)}
	}
	return s.driver.control(kind, in)
}

// sorted is vars by name, without regard to case.
func sorted(vars []Variable) []Variable {
	slices.SortFunc(vars, func(a, b Variable) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return vars
}

// saveModes records the terminal's modes for resetModes: those startup files
// left it with, but for EXTPROC, which stty sane clears (openSUSE's
// /etc/profile runs it).
func (s *Session) saveModes() {
	termios.External(s.ptyFd)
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

// takeUnread takes lines typed to a command that it ended without reading,
// so that the next doesn't get them. They're returned if they were shown as
// they were typed: not a password.
func (s *Session) takeUnread() string {
	fd, err := unix.Open(s.ttyName, unix.O_RDONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return ""
	}
	defer unix.Close(fd)
	var unread []byte
	for buf := make([]byte, 4096); ; {
		n, err := unix.Read(fd, buf)
		if n <= 0 || err != nil {
			break
		}
		unread = append(unread, buf[:n]...)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasSuffix(s.typed, string(unread)) {
		return ""
	}
	return string(unread)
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
		p.code, p.dir, p.unread = result.code, result.dir, result.unread
	}
	if p.signals < 3 {
		s.mu.Unlock()
		return
	}
	delete(s.pending, id)
	if s.running == id {
		s.running = 0
	}
	later := s.historyLater
	s.historyLater = false
	s.mu.Unlock()
	s.emit(Exit{ID: id, Code: p.code, Dir: p.dir, Unread: p.unread})
	if later {
		s.History()
	}
}
