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
	}
	return nil
}
