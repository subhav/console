package shell

import (
	"bufio"
	"strings"

	"golang.org/x/sys/unix"
)

// readControl handles the shell's responses, until it closes its end.
func (s *Shell) readControl() {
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
func (s *Shell) control(kind string, in *responses) Event {
	switch kind {
	case "ready":
		dir := in.field()
		return Ready{Dir: dir}
	case "done":
		id, code, dir := in.number(), in.number(), in.field()
		if in.err != nil {
			return nil
		}
		// The shell doesn't read the terminal, so it's ours to reset
		// between commands.
		unread := s.takeUnread()
		s.signal(id, &pending{code: code, dir: dir, unread: unread})
		return nil
	}
	return nil
}

// takeUnread takes lines typed to a command that it ended without reading,
// so that the next doesn't get them. They're returned if they were shown as
// they were typed: not a password.
func (s *Shell) takeUnread() string {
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
func (s *Shell) signal(id int, result *pending) {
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
	s.mu.Unlock()
	s.emit(Exit{ID: id, Code: p.code, Dir: p.dir, Unread: p.unread})
}
