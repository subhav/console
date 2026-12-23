package shell

import (
	"os"
	"time"
)

// hidden is the command whose output isn't shown: what a shell's line editor
// draws as it completes (see server.zsh).
const hidden = -1

// maxEarly bounds what's kept of a shell's terminal output before it's ready.
const maxEarly = 4096

// readStderr sends what commands write to stderr, until its end.
func (s *Session) readStderr(nonce string) {
	defer s.readers.Done()
	readInto(s.errR, newSplitter(nonce,
		func(id int, data []byte) { s.output(id, "stderr", data) },
		func(id int) { s.signal(id, nil) },
	))
}

// readTerminal sends what commands write to the terminal, and what that
// says of them, until all that hold it have closed it.
func (s *Session) readTerminal(nonce string) {
	defer s.readers.Done()
	sp := newSplitter(nonce, s.terminalOutput, func(id int) {
		s.endPaging() // by a pager that was killed, and never said so
		s.signal(id, nil)
	})
	sp.start = func(id int) {
		s.mu.Lock()
		s.started = id
		s.editor.outputAt = time.Now()
		s.mu.Unlock()
		if id != hidden {
			s.driver.started()
		}
	}
	sp.screen = func(id int, on bool) {
		// Programs that take the full screen set the terminal's mode first.
		// Sent first too, it's known who a key is for once the screen shows.
		if on {
			s.watcher.look(id)
		}
		s.emit(Event{Kind: Screen, ID: id, Alternate: on})
	}
	sp.keys = func(id int, k KeyModes) {
		s.emit(Event{Kind: Keys, ID: id, KeyModes: k})
	}
	sp.query = s.answerQuery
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
	}
	readInto(s.ptmx, sp)
}

func readInto(r *os.File, sp *splitter) {
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		sp.Write(buf[:n])
		if err != nil {
			return
		}
	}
}

// output sends what a command wrote, or with id 0, the shell itself.
func (s *Session) output(id int, stream string, data []byte) {
	if id == hidden {
		return
	}
	if id == 0 {
		s.keepEarly(data)
	}
	s.emit(Event{Kind: Output, ID: id, Stream: stream, Data: string(data)})
	s.stir()
}

// terminalOutput sends what a command wrote to the terminal, but for what's
// a completion's, a pager's, or an echo.
func (s *Session) terminalOutput(id int, data []byte) {
	if id == hidden || s.captured(id, data) || s.paged(id, data) {
		return
	}
	if data = s.dropEcho(id, data); len(data) == 0 {
		return
	}
	if id == 0 && s.driver.quiet() {
		s.keepEarly(data)
		return
	}
	s.output(id, "stdout", data)
}

// keepEarly keeps the end of what the shell writes before it's ready.
func (s *Session) keepEarly(data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready {
		return
	}
	s.early = append(s.early, data...)
	s.early = s.early[max(0, len(s.early)-maxEarly):]
}
