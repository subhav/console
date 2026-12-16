package pager

import (
	"fmt"
	"os"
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

// run starts s.Run, collecting output, and reports pauses on a channel.
func run(s *Stream) (*strings.Builder, *sync.Mutex, chan int, chan [2]int) {
	out, mu, paused, _, done := runSearch(s)
	return out, mu, paused, done
}

// runSearch is run, also reporting searches' ends: the line found, or 0.
func runSearch(s *Stream) (*strings.Builder, *sync.Mutex, chan int, chan int, chan [2]int) {
	var out strings.Builder
	var mu sync.Mutex
	paused := make(chan int, 10)
	found := make(chan int, 10)
	done := make(chan [2]int, 1)
	go func() {
		eof, lines := s.Run(Handler{
			Out: func(b []byte) {
				mu.Lock()
				out.Write(b)
				mu.Unlock()
			},
			Paused: func(lines int) { paused <- lines },
			Found: func(line int, ok bool) {
				if !ok {
					line = 0
				}
				found <- line
			},
		})
		e := 0
		if eof {
			e = 1
		}
		done <- [2]int{e, lines}
	}()
	return &out, &mu, paused, found, done
}

func lines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	return b.String()
}

func TestStreamReadsAsWanted(t *testing.T) {
	r, w, _ := os.Pipe()
	go func() { w.WriteString(lines(100)); w.Close() }()
	s := newStream(r, 10)
	out, mu, paused, done := run(s)
	if got := <-paused; got != 10 {
		t.Fatalf("paused at %d lines, want 10", got)
	}
	mu.Lock()
	if out.String() != lines(10) {
		t.Errorf("read %q, want 10 lines", out.String())
	}
	mu.Unlock()
	s.More(5)
	if got := <-paused; got != 15 {
		t.Fatalf("paused at %d lines, want 15", got)
	}
	s.More(1000)
	select {
	case d := <-done:
		if d != [2]int{1, 100} {
			t.Errorf("Run = %v, want eof after 100 lines", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't reach the end")
	}
	if out.String() != lines(100) {
		t.Error("output differs from what was written")
	}
}

func TestStreamCloseEndsWriter(t *testing.T) {
	r, w, _ := os.Pipe()
	s := newStream(r, 0)
	// More than the pipe holds, so the writer blocks until closed.
	writeErr := make(chan error, 1)
	go func() {
		_, err := w.WriteString(strings.Repeat(lines(1000), 100))
		writeErr <- err
	}()
	_, _, paused, done := run(s)
	<-paused
	select {
	case err := <-writeErr:
		t.Fatalf("writer finished without a reader: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	s.Close()
	if d := <-done; d[0] != 0 {
		t.Errorf("Run = %v, want closed, not eof", d)
	}
	select {
	case err := <-writeErr:
		if err == nil {
			t.Error("write succeeded after the reader closed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("writer still blocked after Close")
	}
}

func TestStreamBuffers(t *testing.T) {
	s := NewStream(10)
	out, _, paused, done := run(s)
	// Output that fits in the buffer doesn't block its writer.
	s.Write([]byte(lines(1000)))
	s.EndInput()
	<-paused
	if out.String() != lines(10) {
		t.Errorf("handed on %q, want 10 lines", out.String())
	}
	s.More(1000)
	if d := <-done; d != [2]int{1, 1000} || out.String() != lines(1000) {
		t.Errorf("Run = %v", d)
	}
}

func TestStreamWriteBlocksWhenFull(t *testing.T) {
	s := NewStream(0)
	_, _, paused, done := run(s)
	<-paused
	wrote := make(chan struct{})
	go func() {
		for range 2 * bufferSize / 4096 {
			s.Write(make([]byte, 4096))
		}
		close(wrote)
	}()
	select {
	case <-wrote:
		t.Fatal("writes past a full buffer didn't block")
	case <-time.After(200 * time.Millisecond):
	}
	// Closed, it discards writes.
	s.Close()
	select {
	case <-wrote:
	case <-time.After(5 * time.Second):
		t.Fatal("writer still blocked after Close")
	}
	if d := <-done; d[0] != 0 {
		t.Errorf("Run = %v, want closed, not eof", d)
	}
}

func TestSearchReadsOnToTheMatch(t *testing.T) {
	r, w, _ := os.Pipe()
	// Coloured, as git's is: the match must ignore the escapes.
	go func() {
		w.WriteString(lines(500) + "\x1b[33mcommit\x1b[m Needle here\n" + lines(5000))
		w.Close()
	}()
	s := newStream(r, 10)
	out, mu, paused, found, _ := runSearch(s)
	<-paused
	s.Search("needle", 100000, 3)
	if line := <-found; line != 501 {
		t.Fatalf("found at line %d, want 501", line)
	}
	if got := <-paused; got != 504 {
		t.Errorf("paused after %d lines, want the match and 3 more: 504", got)
	}
	mu.Lock()
	if !strings.HasSuffix(out.String(), "Needle here\n1\n2\n3\n") {
		t.Errorf("output ends %q", out.String()[out.Len()-40:])
	}
	mu.Unlock()

	// Case matters once the query has a capital.
	s.Search("NEEDLE", 100, 0)
	if line := <-found; line != 0 {
		t.Errorf("found %q at line %d", "NEEDLE", line)
	}
	if got := <-paused; got != 604 {
		t.Errorf("paused after %d lines, want the 100 searched: 604", got)
	}
	s.Close()
}

func TestSearchToTheEnd(t *testing.T) {
	r, w, _ := os.Pipe()
	go func() { w.WriteString(lines(50) + "last line, no newline"); w.Close() }()
	s := newStream(r, 5)
	_, _, paused, found, done := runSearch(s)
	<-paused
	s.Search("no newline", 1000, 10)
	if line := <-found; line != 50 {
		t.Errorf("found at line %d, want the partial line after line 50", line)
	}
	if d := <-done; d[0] != 1 {
		t.Errorf("Run = %v, want the end", d)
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
