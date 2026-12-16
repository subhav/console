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
	var out strings.Builder
	var mu sync.Mutex
	paused := make(chan int, 10)
	done := make(chan [2]int, 1)
	go func() {
		eof, lines := s.Run(func(b []byte) {
			mu.Lock()
			out.Write(b)
			mu.Unlock()
		}, func(lines int) { paused <- lines })
		e := 0
		if eof {
			e = 1
		}
		done <- [2]int{e, lines}
	}()
	return &out, &mu, paused, done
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

func TestHandoff(t *testing.T) {
	l, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, accept := range []bool{true, false} {
		r, w, _ := os.Pipe()
		took := make(chan bool, 1)
		go func() { took <- handOff(l.Path(), int(r.Fd())) }()
		h, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		w.WriteString("hello\n")
		w.Close()
		if !accept {
			h.Decline()
			if <-took {
				t.Error("handOff reported success after Decline")
			}
			continue
		}
		s := h.Accept(10)
		if !<-took {
			t.Error("handOff reported failure after Accept")
		}
		r.Close() // the pager's copy; the server has its own
		out, _, _, done := run(s)
		if d := <-done; d != [2]int{1, 1} || out.String() != "hello\n" {
			t.Errorf("Run = %v, %q", d, out.String())
		}
	}
}
