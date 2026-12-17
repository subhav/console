package shell

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestExpectEcho(t *testing.T) {
	cooked := &unix.Termios{Lflag: unix.ECHO | unix.ICANON, Iflag: unix.ICRNL, Oflag: unix.OPOST | unix.ONLCR}
	for _, c := range []struct{ in, want string }{
		{"bob\n", "bob\r\n"},
		{"a\tb\r", "a\tb\r\n"},
		{"héllo\n", "héllo\r\n"},
		{"ab\x7fc\n", "ab"}, // an erase: up to it
		{"\x04", ""},
	} {
		if got := string(expectEcho(c.in, cooked)); got != c.want {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
	for _, tio := range []*unix.Termios{
		{Lflag: unix.ICANON},                  // no echo: a password
		{Lflag: unix.ECHO, Oflag: unix.OPOST}, // keys: the program echoes
	} {
		if got := expectEcho("x\n", tio); got != nil {
			t.Errorf("modes %+v: %q", tio, got)
		}
	}
}

func TestEchoSplit(t *testing.T) {
	type parts struct{ before, echoed, after string }
	split := func(e *echo, id int, data string) parts {
		b, m, a := e.split(id, []byte(data))
		return parts{string(b), string(m), string(a)}
	}
	now := time.Now()

	e := &echo{id: 1, want: []byte("bob\r\n"), written: now}
	if got := split(e, 2, "bob\r\n"); got != (parts{before: "bob\r\n"}) {
		t.Errorf("another command's output: %+v", got)
	}
	if got := split(e, 1, "Name: bob\r\nhi bob\r\n"); got != (parts{"Name: ", "bob\r\n", "hi bob\r\n"}) {
		t.Errorf("in one read: %+v", got)
	}
	if len(e.want) != 0 {
		t.Error("still expecting after the echo")
	}

	// Across reads.
	e = &echo{id: 1, want: []byte("bob\r\n"), written: now}
	if got := split(e, 1, "Name: bo"); got != (parts{"Name: ", "bo", ""}) {
		t.Errorf("first read: %+v", got)
	}
	if got := split(e, 1, "b\r\nhi"); got != (parts{"", "b\r\n", "hi"}) {
		t.Errorf("second read: %+v", got)
	}

	// Output queued before the input comes first, in a read of its own.
	e = &echo{id: 1, want: []byte("y\r\n"), written: now}
	if got := split(e, 1, "working...\r\n"); got != (parts{before: "working...\r\n"}) {
		t.Errorf("before the echo: %+v", got)
	}
	if got := split(e, 1, "y\r\n"); got != (parts{"", "y\r\n", ""}) {
		t.Errorf("the echo, after: %+v", got)
	}

	// No echo after all (the program changed modes): given up on.
	e = &echo{id: 1, want: []byte("y\r\n"), written: now.Add(-time.Second)}
	split(e, 1, "something else")
	if got := split(e, 1, "y\r\n"); got.echoed != "" {
		t.Errorf("echo matched long after: %+v", got)
	}
	// Begun, and then something else: given up on.
	e = &echo{id: 1, want: []byte("abc\r\n"), written: now}
	split(e, 1, "ab")
	if got := split(e, 1, "XYZ"); got != (parts{before: "XYZ"}) || len(e.want) != 0 {
		t.Errorf("after a mismatch: %+v, still want %q", got, e.want)
	}
}

// What's typed to a program reading lines comes back as stdin, between its
// output, not as part of it.
func TestEchoIsStdin(t *testing.T) {
	h := start(t)
	if err := h.s.Run(1, `printf "Name: "; read n; echo "hi $n"`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Output && strings.Contains(e.Data, "Name: ") })
	h.s.Input(1, "bob\n")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.out[1]["stdin"]; got != "bob\r\n" {
		t.Errorf("stdin %q", got)
	}
	if got := h.text(1); got != "Name: hi bob\r\n" {
		t.Errorf("stdout %q", got)
	}
	// In order: the prompt, what was typed, the answer.
	var order []string
	for _, e := range h.log {
		if e.Kind == Output && e.ID == 1 && e.Stream != "stderr" {
			order = append(order, e.Stream)
		}
	}
	if strings.Join(slicesCompact(order), " ") != "stdout stdin stdout" {
		t.Errorf("streams in order %v", order)
	}

	// Input that isn't echoed (a password) is nobody's stdin.
	if err := h.s.Run(2, `read -s -p "pw: " pw; echo; echo "got $pw"`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Mode && e.ID == 2 && !e.Echo })
	h.s.Input(2, "secret\n")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 2 })
	if got := h.out[2]["stdin"]; got != "" {
		t.Errorf("password as stdin: %q", got)
	}
}

func slicesCompact(s []string) []string {
	var out []string
	for _, v := range s {
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}
	return out
}
