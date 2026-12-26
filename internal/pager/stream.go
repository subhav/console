package pager

import (
	"bytes"
	"sync"
)

const (
	// bufferSize is how much paged output a Stream holds that it hasn't
	// handed on. Output that fits doesn't hold up its program, which can finish.
	bufferSize = 1 << 20
	// maxOut is how much is handed on at once.
	maxOut = 32 << 10
	// maxLine is how many bytes without a newline count as a line, so output
	// with no newlines can't be read without limit.
	maxLine = 1 << 10
)

// Stream passes on paged output as far as wanted: Write puts output in, and
// Run hands it on.
type Stream struct {
	mu     sync.Mutex
	cond   *sync.Cond // of any change to what follows
	data   []byte     // written, and not handed on yet
	ended  bool       // no more is to be written
	want   int        // lines still wanted
	closed bool       // nothing more is to be handed on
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

// Close stops passing output on, and discards what's written after.
func (s *Stream) Close() { s.change(func() { s.closed = true }) }

// idle reports whether there's nothing to read for. s.mu is held.
func (s *Stream) idle() bool {
	return s.want <= 0 && !s.closed
}

// short reports whether more must be written before Run can go on. s.mu is
// held.
func (s *Stream) short() bool {
	return len(s.data) == 0 && !s.closed && !s.ended
}

// Handler receives what a Stream reads.
type Handler struct {
	Out func(data []byte)
	// Paused: it has read all the lines wanted, and waits for More.
	Paused func(lines int)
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
		if s.idle() {
			s.mu.Unlock()
			h.Paused(lines)
			s.mu.Lock()
		}
		for s.idle() || s.short() {
			s.cond.Wait()
		}
		// Only Run takes from data, so it can be read without mu.
		data, want, closed := s.data, s.want, s.closed
		s.mu.Unlock()

		if closed {
			return false, lines
		}
		if len(data) == 0 {
			return true, lines
		}
		piece, n := cut(data[:min(len(data), maxOut)], want)
		out(piece, n)
		s.change(func() { s.want -= n })
	}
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
