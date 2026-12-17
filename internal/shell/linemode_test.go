package shell

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestEchoOf(t *testing.T) {
	cooked := &unix.Termios{Lflag: unix.ECHO | unix.ICANON, Iflag: unix.ICRNL, Oflag: unix.OPOST | unix.ONLCR}
	for _, c := range []struct{ in, want string }{
		{"bob\n", "bob\r\n"},
		{"a\tb\r", "a\tb\r\n"},
		{"héllo\n", "héllo\r\n"},
		{"\x04", ""},
		{"y", "y"}, // a key, to a program reading keys with echo on
	} {
		if got := echoOf(c.in, cooked); got != c.want {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
	if got := echoOf("secret\n", &unix.Termios{Lflag: unix.ICANON}); got != "" {
		t.Errorf("with echo off: %q", got)
	}
}

// The terminal doesn't echo: what's typed is shown as stdin, between the
// output, and the program's output is its own.
func TestTypedIsStdin(t *testing.T) {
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
	var order []string
	for _, e := range h.log {
		if e.Kind == Output && e.ID == 1 && (len(order) == 0 || order[len(order)-1] != e.Stream) {
			order = append(order, e.Stream)
		}
	}
	if strings.Join(order, " ") != "stdout stdin stdout" {
		t.Errorf("streams in order %v", order)
	}

	// Typed with echo off (a password): not shown at all.
	if err := h.s.Run(2, `read -s -p "pw: " pw; echo; echo "got $pw"`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Mode && e.ID == 2 && !e.Echo })
	h.s.Input(2, "secret\n")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 2 })
	if got := h.out[2]["stdin"]; got != "" {
		t.Errorf("the password showed: %q", got)
	}
	if got := h.text(2); got != "\r\ngot secret\r\n" {
		t.Errorf("stdout %q", got)
	}

	// A key read on its own, with echo on (read -n1), is shown too.
	if err := h.s.Run(3, `read -n1 k; echo " got $k"`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Mode && e.ID == 3 && !e.Canonical })
	h.s.Input(3, "y")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 3 })
	if got, out := h.out[3]["stdin"], h.text(3); got != "y" || out != " got y\r\n" {
		t.Errorf("stdin %q, stdout %q", got, out)
	}
}

// ^C to a program reading keys (signals off) is the key, not SIGINT.
func TestInterruptReachesRawProgram(t *testing.T) {
	h := start(t)
	if err := h.s.Run(1, `stty raw -echo; k=$(head -c1 | od -An -tx1); stty sane; echo "key$k"`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Mode && e.ID == 1 && !e.Canonical })
	time.Sleep(50 * time.Millisecond)
	h.s.Interrupt(1)
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.text(1); !strings.Contains(got, "key 03") {
		t.Errorf("output %q", got)
	}
}

// A command that clears EXTPROC (stty sane does) has the kernel echo for the
// rest of it, but the next command has the terminal as it was.
func TestLineDisciplineComesBack(t *testing.T) {
	h := start(t)
	if err := h.s.Run(1, `stty sane`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if err := h.s.Run(2, `read n; echo "hi $n"`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Job && e.ID == 2 })
	h.s.Input(2, "bob\n")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 2 })
	if got := h.out[2]["stdin"]; got != "bob\r\n" {
		t.Errorf("stdin %q", got)
	}
	if got := h.text(2); got != "hi bob\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestMapInput(t *testing.T) {
	tio := &unix.Termios{Iflag: unix.ICRNL}
	if got := mapInput("a\rb\n", tio); got != "a\nb\n" {
		t.Errorf("ICRNL: %q", got)
	}
	if got := mapInput("a\rb\n", &unix.Termios{}); got != "a\rb\n" {
		t.Errorf("raw: %q", got)
	}
	if got := mapInput("a\r\nb", &unix.Termios{Iflag: unix.IGNCR | unix.INLCR}); got != "a\rb" {
		t.Errorf("IGNCR|INLCR: %q", got)
	}
}

// Enter, sent as a terminal sends it, ends a line for a program reading
// keys (bash's read -n), as the kernel's ICRNL would have made it.
func TestEnterReachesKeyReader(t *testing.T) {
	h := start(t)
	if err := h.s.Run(1, `IFS= read -rsn1 k; [ -z "$k" ] && echo enter`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Mode && e.ID == 1 && !e.Canonical })
	h.s.Input(1, "\r")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.text(1); got != "enter\r\n" {
		t.Errorf("output %q", got)
	}
}
