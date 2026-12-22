package shell

import (
	"os"

	"github.com/raggedy/console/internal/vt"
)

// hidden is the command whose output isn't shown: what a shell's line editor
// draws as it completes (see server.zsh).
const hidden = -1

func (s *Session) readStream(r *os.File, stream, nonce string) {
	defer s.readers.Done()
	sp := newSplitter(nonce,
		func(id int, data []byte) {
			if id == hidden {
				return
			}
			if r == s.ptmx && (s.captured(id, data) || s.paged(id, data)) {
				return
			}
			if r == s.ptmx {
				if data = s.dropEchoes(id, data); len(data) == 0 {
					return
				}
			}
			// Fish's line editor draws its prompt and command line between
			// commands, for no one.
			if id == 0 {
				s.mu.Lock()
				if !s.ready {
					s.early = append(s.early, data...)
					if n := len(s.early); n > maxEarly {
						s.early = s.early[n-maxEarly:]
					}
				}
				s.mu.Unlock()
			}
			if r == s.ptmx && s.driver.quiet() && id == 0 {
				return
			}
			s.emit(Event{Kind: Output, ID: id, Stream: stream, Data: string(data)})
		},
		func(id int) { s.signal(id, nil) },
	)
	if r == s.ptmx {
		sp.start = func(id int) {
			s.mu.Lock()
			s.started = id
			s.mu.Unlock()
		}
		sp.screen = func(id int, alternate bool) {
			s.emit(Event{Kind: Screen, ID: id, Alternate: alternate})
		}
		sp.keys = func(id int, k KeyModes) {
			s.emit(Event{Kind: Keys, ID: id, KeyModes: k})
		}
		sp.query = func(seq *vt.Sequence) {
			if sp.cur == hidden {
				return
			}
			s.mu.Lock()
			a := answer(seq, s.rows, s.colors)
			s.mu.Unlock()
			if a != "" {
				select {
				case s.answers <- a:
				default: // a flood of queries: drop it, as a terminal may
				}
			}
		}
		sp.openKey = []byte(s.openKey)
		sp.open = func(id int, url string) {
			s.emit(Event{Kind: Browse, ID: id, Data: url})
		}
		if s.pagerOn {
			sp.page = func(id, pid int, end bool) {
				if end {
					s.endPaging()
				} else {
					s.startPaging(id, pid)
				}
			}
			// A pager that was killed never says it ended.
			done := sp.done
			sp.done = func(id int) {
				s.endPaging()
				done(id)
			}
		}
	}
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			sp.Write(buf[:n])
		}
		if err != nil {
			// The pty returns EIO once bash and everything it started
			// have closed the terminal.
			return
		}
	}
}

// answerQueries writes answers to programs' queries (see answer) to the
// terminal, as typed there, in the order asked. Apart from reading the
// terminal, which a program blocked on a full terminal would stop.
func (s *Session) answerQueries() {
	for {
		select {
		case a := <-s.answers:
			s.ptyMu.Lock()
			s.ptmx.WriteString(a)
			s.ptyMu.Unlock()
		case <-s.stop:
			return
		}
	}
}

// SetColors sets the colors programs are told, if they ask the terminal:
// the client's, which change as the system goes light or dark.
func (s *Session) SetColors(c Colors) {
	s.mu.Lock()
	s.colors = c
	s.mu.Unlock()
}
