package shell

import (
	"github.com/raggedy/console/internal/pager"
)

// paging is a pager (pager.Main) writing paged output to the terminal.
type paging struct {
	id     int // command
	pid    int
	stream *pager.Stream
}

// startPaging takes the output of the pager pid, which command id started,
// until it ends. Paged output outside a command (none is running) is left to
// print.
func (s *Shell) startPaging(id, pid int) {
	s.endPaging()
	s.mu.Lock()
	if id == 0 || id != s.running || s.closed {
		s.mu.Unlock()
		return
	}
	// A few screens at first: short output reads to the end at once.
	stream := pager.NewStream(3 * s.rows)
	if old := s.pagers[id]; old != nil {
		old.Close()
	}
	s.pagers[id] = stream
	s.paging = &paging{id: id, pid: pid, stream: stream}
	s.mu.Unlock()
	s.emit(Pager{ID: id, State: "open"})
	go s.readPager(id, stream)
}

// paged passes output of command id to its pager stream, if it's paged, and
// reports whether it was. This can block until the client wants more, which
// holds up the program writing it.
func (s *Shell) paged(id int, data []byte) bool {
	s.mu.Lock()
	p := s.paging
	s.mu.Unlock()
	if p == nil || p.id != id {
		return false
	}
	p.stream.Write(data)
	return true
}

// endPaging ends the paged output coming in, if any.
func (s *Shell) endPaging() {
	s.mu.Lock()
	p := s.paging
	s.paging = nil
	s.mu.Unlock()
	if p != nil {
		p.stream.EndInput()
	}
}

func (s *Shell) readPager(id int, stream *pager.Stream) {
	eof, lines := stream.Run(pager.Handler{
		Out:    func(data []byte) { s.emit(Output{ID: id, Stream: "pager", Data: string(data)}) },
		Paused: func(lines int) { s.emit(Pager{ID: id, State: "paused", Lines: lines}) },
	})
	s.mu.Lock()
	if s.pagers[id] == stream {
		delete(s.pagers, id)
	}
	s.mu.Unlock()
	state := "closed"
	if eof {
		state = "end"
	}
	s.emit(Pager{ID: id, State: state, Lines: lines})
}

// PagerMore reads lines more lines of command id's paged output.
func (s *Shell) PagerMore(id, lines int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.pagers[id]; p != nil && lines > 0 {
		p.More(lines)
	}
}
