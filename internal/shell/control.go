package shell

import (
	"bufio"
	"os"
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
		switch kind {
		case "ready":
			dir := in.field()
			s.driver.ready()
			s.mu.Lock()
			s.ready, s.early = true, nil
			s.mu.Unlock()
			s.emit(Event{Kind: Ready, Dir: dir})
		case "done":
			id, code, dir := in.number(), in.number(), in.field()
			if in.err != nil {
				return
			}
			// The shell doesn't read the terminal, so it's ours to reset
			// between commands.
			unread := s.takeUnread()
			s.resetModes()
			s.signal(id, &pending{code: code, dir: dir, unread: unread})
		case "dir":
			dir := in.field()
			if in.err == nil {
				s.emit(Event{Kind: Dir, Dir: dir})
			}
		case "vars": // after each of these
			back, forward := in.field() != "", in.field() != ""
			values := in.take(len(s.vars))
			if in.err == nil {
				s.reportVars(back, forward, values)
			}
		case "variables":
			fields := in.fields()
			var vars []Variable
			for ; len(fields) >= 3; fields = fields[3:] {
				vars = append(vars, Variable{Name: fields[0], Value: fields[1], Exported: fields[2] != ""})
			}
			if in.err == nil {
				s.emit(Event{Kind: Variables, Variables: sorted(vars)})
			}
		default:
			s.driver.control(kind, in)
		}
	}
}

// sorted is vars by name, without regard to case.
func sorted(vars []Variable) []Variable {
	slices.SortFunc(vars, func(a, b Variable) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return vars
}

// reportVars sends the values of Options.Vars, and whether the shell has
// directories to go back and forward to, if they changed.
func (s *Session) reportVars(back, forward bool, values []string) {
	if s.values != nil && slices.Equal(values, s.values) && s.back == back && s.forward == forward {
		return
	}
	s.values, s.back, s.forward = values, back, forward
	vars := make(map[string]string, len(values))
	for i, v := range values {
		vars[s.vars[i]] = v
	}
	s.emit(Event{Kind: Vars, Vars: vars, Back: back, Forward: forward})
}

// typeKey types key at the terminal, for the shell itself: fish's line
// editor reads one to serve (see fishDriver.control).
func (s *Session) typeKey(key string) {
	s.ptyMu.Lock()
	s.ptmx.WriteString(key)
	s.ptyMu.Unlock()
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
	s.emit(Event{Kind: Exit, ID: id, Code: p.code, Dir: p.dir, Data: p.unread})
	if later {
		s.History()
	}
}
