package shell

import (
	"syscall"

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
		Found: func(line int, found bool) {
			if found {
				s.emit(Pager{ID: id, State: "found", Lines: line})
			} else {
				s.emit(Pager{ID: id, State: "notfound"})
			}
		},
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

// searchLimit is how many lines a search looks through before giving up, so
// one search sends at most this much more output to the client.
const searchLimit = 200_000

// PagerSearch reads command id's paged output on until a line contains
// query (see pager.Stream.Search), then a screen more. A Pager event with State
// "found" (Lines is the line) or "notfound" (not in the next searchLimit
// lines, or before the end) answers it.
func (s *Shell) PagerSearch(id int, query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.pagers[id]; p != nil && query != "" {
		p.Search(query, searchLimit, s.rows)
	}
}

// PagerClose stops reading command id's paged output, which ends the program
// writing it as quitting less would.
func (s *Shell) PagerClose(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closePager(id)
}

// closePager closes command id's pager stream, discarding what's still to
// come, and asks the pager to quit if it's still writing. s.mu is held.
func (s *Shell) closePager(id int) {
	if p := s.pagers[id]; p != nil {
		p.Close()
	}
	if p := s.paging; p != nil && p.id == id && p.pid > 0 {
		// Anything can write a marker, so only signal a process that's part
		// of what's running: in the terminal's foreground process group.
		if pgid, err := syscall.Getpgid(p.pid); err == nil {
			if fg, ok := s.foreground(); ok && fg != 0 && fg == pgid {
				syscall.Kill(p.pid, syscall.SIGTERM)
			}
		}
	}
}

// closePagers closes every pager stream that's still written to: the rest are
// about to be read to the end. s.mu is held.
func (s *Shell) closePagers() {
	for id, p := range s.pagers {
		if !p.Ended() {
			s.closePager(id)
		}
	}
}
