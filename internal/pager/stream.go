package pager

import (
	"bytes"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/raggedy/console/internal/vt"
)

const (
	// bufferSize is how much paged output a Stream holds that it hasn't
	// handed on. Output that fits doesn't hold up its program, which can finish.
	bufferSize = 1 << 20
	// maxOut is how much is handed on at once.
	maxOut = 32 << 10
	// maxLine is how many bytes without a newline count as a line, so output
	// with no newlines can't be read without limit. A search looks at longer
	// ones whole, if a Stream can hold them.
	maxLine = 1 << 10
)

// Stream passes on paged output as far as wanted: Write puts output in, and
// Run hands it on. That's to hold up a program that writes more than is read;
// once the output has ended, the rest of it is handed on too, as nothing's
// left to hold up.
type Stream struct {
	mu     sync.Mutex
	cond   *sync.Cond // of any change to what follows
	data   []byte     // written, and not handed on yet
	ended  bool       // no more is to be written
	want   int        // lines still wanted
	search *search    // a search reading on until a line matches
	closed bool       // nothing more is to be handed on
}

type search struct {
	match func(line string) bool
	left  int // lines still to look through, at most
	after int // lines to read after the match, so it's seen in context
}

// NewStream makes a Stream that wants lines lines at first.
func NewStream(lines int) *Stream {
	s := &Stream{want: lines}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// change changes s, and wakes what waits for that.
func (s *Stream) change(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
	s.cond.Broadcast()
}

// Write adds paged output. It blocks while the Stream holds as much as it
// will, and discards output once the Stream is closed.
func (s *Stream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.data) >= bufferSize && !s.closed {
		s.cond.Wait()
	}
	if !s.closed && !s.ended {
		s.data = append(s.data, p...)
		s.cond.Broadcast()
	}
	return len(p), nil
}

// EndInput says the paged output has ended: Run reads to its end.
func (s *Stream) EndInput() { s.change(func() { s.ended = true }) }

// More asks for lines more lines.
func (s *Stream) More(lines int) { s.change(func() { s.want += lines }) }

// Search reads on, as less's "/" does, until a line matches query (see
// matcher) or it has looked through limit lines, then reads after lines
// more. It replaces a search in progress.
func (s *Stream) Search(query string, limit, after int) {
	s.change(func() { s.search = &search{match: matcher(query), left: limit, after: after} })
}

// Ended reports whether all of the output has been written.
func (s *Stream) Ended() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended
}

// Close stops passing output on, and discards what's written after.
func (s *Stream) Close() { s.change(func() { s.closed = true }) }

// idle reports whether there's nothing to read for. s.mu is held.
func (s *Stream) idle() bool {
	return s.want <= 0 && s.search == nil && !s.closed
}

// short reports whether more must be written before Run can go on: a search
// looks at whole lines. s.mu is held.
func (s *Stream) short() bool {
	switch {
	case s.closed || s.ended:
		return false
	case s.search != nil:
		return len(s.data) < bufferSize && bytes.IndexByte(s.data, '\n') < 0
	}
	return len(s.data) == 0
}

// Handler receives what a Stream reads.
type Handler struct {
	Out func(data []byte)
	// Paused: it has read all the lines wanted, and waits for More,
	// Search, or the end of the output.
	Paused func(lines int)
	// Found: a search ended, with a match at line line (counting from 1), or
	// none within its limit or before the end.
	Found func(line int, found bool)
}

// Run reads until the end of the output or Close, passing what it reads to
// h. It returns whether it reached the end, and how many lines it read.
func (s *Stream) Run(h Handler) (eof bool, lines int) {
	defer s.Close()
	// out hands on piece, the start of what's held: so many lines.
	out := func(piece []byte, n int) {
		if len(piece) > 0 {
			s.change(func() { s.data = s.data[len(piece):] })
			h.Out(piece)
			lines += n
		}
	}
	for {
		s.mu.Lock()
		if s.idle() && !(s.ended && len(s.data) == 0) {
			s.mu.Unlock()
			h.Paused(lines)
			s.mu.Lock()
		}
		for s.idle() && !s.ended || s.short() {
			s.cond.Wait()
		}
		if s.idle() {
			s.want = len(s.data) // more lines than there are
		}
		// Only Run takes from data, so it can be read without mu.
		data, ended, want, sr, closed := s.data, s.ended, s.want, s.search, s.closed
		s.mu.Unlock()

		if closed {
			return false, lines
		}
		if sr != nil {
			size, found := sr.look(data, ended)
			out(cut(data[:size], size))
			if found || sr.left == 0 || ended && size == len(data) {
				s.endSearch(sr, found)
				if found {
					h.Found(lines, true)
				} else {
					h.Found(0, false)
				}
			}
			if ended && size == len(data) {
				return true, lines
			}
			continue
		}
		if len(data) == 0 {
			return true, lines
		}
		piece, n := cut(data[:min(len(data), maxOut)], want)
		out(piece, n)
		s.change(func() { s.want -= n })
	}
}

// look looks for a match in the lines of data, whose last may be unfinished
// unless the output ended. It returns how much it looked at.
func (sr *search) look(data []byte, ended bool) (size int, found bool) {
	for !found && sr.left > 0 && size < len(data) {
		line, _, whole := bytes.Cut(data[size:], []byte("\n"))
		if !whole && !ended && len(line) < bufferSize {
			break
		}
		found = sr.match(plain(line))
		size = min(size+len(line)+1, len(data))
		sr.left--
	}
	return size, found
}

// endSearch clears sr if it's still the search in progress. If found, the
// lines it reads after the match are what's wanted next.
func (s *Stream) endSearch(sr *search, found bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.search != sr {
		return
	}
	s.search = nil
	if found {
		s.want = sr.after
	}
}

// matcher returns whether a line contains query, ignoring case unless query
// has a capital letter. (The client matches the same way.)
func matcher(query string) func(line string) bool {
	if strings.ToLower(query) != query {
		return func(line string) bool { return strings.Contains(line, query) }
	}
	return func(line string) bool { return strings.Contains(strings.ToLower(line), query) }
}

// plain is a line's text as shown: without escape sequences, and with
// backspace overstrikes (man's bold and underline) applied.
func plain(b []byte) string {
	var sc vt.Scanner
	var out []byte
	for len(b) > 0 {
		n, found := sc.Next(b)
		switch {
		case found == vt.Text:
			out = append(out, b[:n]...)
		case found == vt.Control && b[n-1] == '\t':
			out = append(out, '\t')
		case found == vt.Control && b[n-1] == '\b':
			_, size := utf8.DecodeLastRune(out)
			out = out[:len(out)-size]
		}
		b = b[n:]
	}
	return string(out)
}

// cut returns the start of b holding at most want lines, and how many lines
// it holds. A trailing partial line is included but not counted.
func cut(b []byte, want int) ([]byte, int) {
	n, i := 0, 0
	for n < want && i < len(b) {
		end := min(len(b), i+maxLine)
		if k := bytes.IndexByte(b[i:end], '\n'); k >= 0 {
			i += k + 1
			n++
		} else if end-i == maxLine {
			i = end
			n++
		} else {
			i = end
		}
	}
	return b[:i], n
}
