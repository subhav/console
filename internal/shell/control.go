package shell

import (
	"bufio"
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
		s.signal(id, &pending{code: code, dir: dir})
		return nil
	}
	return nil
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
	s.emit(Exit{ID: id, Code: p.code, Dir: p.dir})
}
