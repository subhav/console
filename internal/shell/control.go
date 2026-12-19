package shell

import (
	"bufio"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func (s *Session) readControl(r io.Reader) {
	defer s.readers.Done()
	br := bufio.NewReader(r)
	field := func() (string, error) {
		f, err := br.ReadString(0)
		return strings.TrimSuffix(f, "\x00"), err
	}
	// fields reads a count, then that many fields.
	fields := func() ([]string, error) {
		n, err := field()
		if err != nil {
			return nil, err
		}
		count, _ := strconv.Atoi(n)
		out := make([]string, 0, min(count, 1000))
		for range count {
			f, err := field()
			if err != nil {
				return nil, err
			}
			out = append(out, f)
		}
		return out, nil
	}
	for {
		kind, err := field()
		if err != nil {
			return
		}
		switch kind {
		case "ready":
			dir, _ := field()
			if s.fish != nil {
				// Fish 3 serves from its line editor, which has changed
				// them (see server.fish).
				s.resetModes()
			} else {
				s.saveModes()
			}
			s.mu.Lock()
			s.ready, s.early = true, nil
			s.mu.Unlock()
			s.emit(Event{Kind: Ready, Dir: dir})
		case "modes", "latemodes": // fish, as its server loads: answered once saved
			s.saveModes()
			if kind == "latemodes" {
				s.mu.Lock()
				s.modes = externalModes(s.modes)
				s.mu.Unlock()
			}
			s.mu.Lock()
			s.req.Write([]byte{0})
			s.mu.Unlock()
		case "interrupted": // fish, serving again after SIGINT
			// From its line editor, which left its own modes: a command
			// started in them would read keys, not lines.
			s.resetModes()
			// What it was asked before now it skips; Go answers it.
			s.mu.Lock()
			if !s.closed {
				s.fishRequest("resume")
			}
			s.mu.Unlock()
			s.askedDropped()
		case "key": // fish, at its line editor's prompt: to serve
			s.ptyMu.Lock()
			s.ptmx.WriteString(requestKey)
			s.ptyMu.Unlock()
		case "exit": // fish 3, exiting
			codeStr, err := field()
			if err != nil {
				return
			}
			code, err := strconv.Atoi(codeStr)
			if err == nil {
				s.mu.Lock()
				s.fish.exitCode = &code
				s.mu.Unlock()
			}
		case "elapsed": // fish, as a command finishes
			s.mu.Lock()
			ms := time.Since(s.fish.runAt).Milliseconds()
			s.req.WriteString(strconv.FormatInt(ms, 10) + "\x00")
			s.mu.Unlock()
		case "done":
			idStr, _ := field()
			codeStr, _ := field()
			dir, err := field()
			if err != nil {
				return
			}
			id, _ := strconv.Atoi(idStr)
			code, _ := strconv.Atoi(codeStr)
			// The shell doesn't read the terminal, so it's ours to reset
			// between commands.
			s.resetModes()
			s.signal(id, &pending{code: code, dir: dir})
		case "history":
			text, err := field()
			if err != nil {
				return
			}
			s.emit(Event{Kind: History, Entries: parseHistory(text)})
		case "dir":
			dir, err := field()
			if err != nil {
				return
			}
			s.emit(Event{Kind: Dir, Dir: dir})
		case "fishhistory":
			entries, err := fields()
			if err != nil {
				return
			}
			slices.Reverse(entries) // fish gives the newest first
			s.emit(Event{Kind: History, Entries: entries})
		case "suggestion":
			idStr, _ := field()
			text, err := field()
			if err != nil {
				return
			}
			id, _ := strconv.Atoi(idStr)
			s.answered(Suggestion, id)
			s.emit(Event{Kind: Suggestion, Req: id, Data: text})
			s.suggested()
		case "candidates":
			idStr, _ := field()
			word, _ := field()
			id, _ := strconv.Atoi(idStr)
			items, err := fields()
			if err != nil {
				return
			}
			s.answered(Completions, id)
			s.emit(Event{Kind: Completions, Req: id, Word: word, Items: fishCompletions(items)})
		case "completions":
			idStr, _ := field()
			opts, _ := field()
			id, _ := strconv.Atoi(idStr)
			countStr, _ := field()
			count, _ := strconv.Atoi(countStr)
			items := make([]string, 0, min(count, 1000))
			for range count {
				f, err := field()
				if err != nil {
					return
				}
				items = append(items, f)
			}
			s.mu.Lock()
			w := s.words[id]
			delete(s.words, id)
			s.mu.Unlock()
			s.emit(Event{Kind: Completions, Req: id, Word: w.raw, Items: completions(w, items, opts)})
		}
	}
}

// saveModes records the terminal's modes for resetModes.
func (s *Session) saveModes() {
	if tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS); err == nil {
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
	if tio != nil {
		unix.IoctlSetTermios(s.ptyFd, unix.TCSETS, tio)
	}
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
