package pager

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCut(t *testing.T) {
	long := strings.Repeat("x", 2500)
	for _, tc := range []struct {
		in   string
		want int
		out  string
		n    int
	}{
		{"a\nb\nc\n", 2, "a\nb\n", 2},
		{"a\nb\nc\n", 5, "a\nb\nc\n", 3},
		{"a\nb", 5, "a\nb", 1},
		{long, 1, long[:1024], 1},
		{long, 5, long, 2},
	} {
		out, n := cut([]byte(tc.in), tc.want)
		if string(out) != tc.out || n != tc.n {
			t.Errorf("cut(%.10q, %d) = %.10q, %d; want %.10q, %d", tc.in, tc.want, out, n, tc.out, tc.n)
		}
	}
}

// A reader runs a stream, keeping what it reads.
type reader struct {
	mu     sync.Mutex
	out    strings.Builder
	paused chan int // after so many lines
	found  chan int // the line a search ended at, or 0
	done   chan end
}

// end is how Run returned.
type end struct {
	eof   bool
	lines int
}

func read(s *Stream) *reader {
	r := &reader{paused: make(chan int, 10), found: make(chan int, 10), done: make(chan end, 1)}
	go func() {
		eof, lines := s.Run(Handler{
			Out: func(b []byte) {
				r.mu.Lock()
				defer r.mu.Unlock()
				r.out.Write(b)
			},
			Paused: func(lines int) { r.paused <- lines },
			Found: func(line int, ok bool) {
				if !ok {
					line = 0
				}
				r.found <- line
			},
		})
		r.done <- end{eof, lines}
	}()
	return r
}

// text is what's been read.
func (r *reader) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.String()
}

// next is what comes next on one of a reader's channels.
func next[T any](t *testing.T, c chan T) (v T) {
	t.Helper()
	select {
	case v = <-c:
	case <-time.After(5 * time.Second):
		t.Fatal("nothing came")
	}
	return v
}

func lines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	return b.String()
}

// write writes out to s in pieces, as a program does, and ends it.
func write(s *Stream, out string) {
	for piece := range slices.Chunk([]byte(out), 100) {
		s.Write(piece)
	}
	s.EndInput()
}

func TestStreamReadsAsWanted(t *testing.T) {
	s := NewStream(10)
	s.Write([]byte(lines(100)))
	r := read(s)
	if got := next(t, r.paused); got != 10 || r.text() != lines(10) {
		t.Fatalf("paused at %d lines, want 10, with %q", got, r.text())
	}
	s.More(5)
	if got := next(t, r.paused); got != 15 {
		t.Fatalf("paused at %d lines, want 15", got)
	}
	// Once it has all been written, the rest comes unasked.
	s.EndInput()
	if got := next(t, r.done); got != (end{true, 100}) || r.text() != lines(100) {
		t.Errorf("ended %v, want all 100 lines, with %q", got, r.text())
	}
}

func TestStreamBuffers(t *testing.T) {
	s := NewStream(10)
	r := read(s)
	// Output that fits in the buffer doesn't block its writer.
	s.Write([]byte(lines(1000)))
	next(t, r.paused)
	if got := r.text(); got != lines(10) {
		t.Errorf("handed on %q, want 10 lines", got)
	}
	s.EndInput()
	if got := next(t, r.done); got != (end{true, 1000}) || r.text() != lines(1000) {
		t.Errorf("ended %v", got)
	}
}

func TestStreamWriteBlocksWhenFull(t *testing.T) {
	s := NewStream(0)
	r := read(s)
	next(t, r.paused)
	wrote := make(chan bool, 1)
	go func() {
		for range 2 * bufferSize / 4096 {
			s.Write(make([]byte, 4096))
		}
		wrote <- true
	}()
	select {
	case <-wrote:
		t.Fatal("writes past a full buffer didn't block")
	case <-time.After(200 * time.Millisecond):
	}
	// Closed, it discards writes.
	s.Close()
	next(t, wrote)
	if got := next(t, r.done); got.eof {
		t.Errorf("ended %v, want closed, not eof", got)
	}
}

func TestSearchReadsOnToTheMatch(t *testing.T) {
	s := NewStream(10)
	// Colored, as git's is: the match must ignore the escapes.
	s.Write([]byte(lines(500) + "\x1b[33mcommit\x1b[m Needle here\n" + lines(5000)))
	r := read(s)
	next(t, r.paused)
	s.Search("needle", 100000, 3)
	if line := next(t, r.found); line != 501 {
		t.Fatalf("found at line %d, want 501", line)
	}
	if got := next(t, r.paused); got != 504 {
		t.Errorf("paused after %d lines, want the match and 3 more: 504", got)
	}
	if got := r.text(); !strings.HasSuffix(got, "Needle here\n1\n2\n3\n") {
		t.Errorf("output ends %q", got[len(got)-40:])
	}

	// Case matters once the query has a capital.
	s.Search("NEEDLE", 100, 0)
	if line := next(t, r.found); line != 0 {
		t.Errorf("found %q at line %d", "NEEDLE", line)
	}
	if got := next(t, r.paused); got != 604 {
		t.Errorf("paused after %d lines, want the 100 searched: 604", got)
	}
	s.Close()
}

func TestSearchToTheEnd(t *testing.T) {
	s := NewStream(5)
	s.Search("no newline", 1000, 10)
	go write(s, lines(50)+"last line, no newline")
	r := read(s)
	if line := next(t, r.found); line != 50 {
		t.Errorf("found at line %d, want the partial line after line 50", line)
	}
	if got := next(t, r.done); !got.eof {
		t.Errorf("ended %v, want the end", got)
	}
}

func TestPlain(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[1;31mred\x1b[0m text":            "red text",
		"N\bNA\bAM\bME\bE":                     "NAME",
		"_\bu_\bl":                             "ul",
		"a\tb\r":                               "a\tb",
		"\x1b]8;;http://x\x07link\x1b]8;;\x07": "link",
	} {
		if got := plain([]byte(in)); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}
