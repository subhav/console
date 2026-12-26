package shell

import (
	"os/exec"
	"slices"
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

// startBC starts bc, which reads lines in readline: it's linked with that on
// Debian and Ubuntu.
func startBC(t *testing.T) (h *harness, id int) {
	t.Helper()
	const bc = "/usr/bin/bc"
	if out, err := exec.Command("ldd", bc).Output(); err != nil || !strings.Contains(string(out), "libreadline") {
		t.Skip("no " + bc + " with readline")
	}
	h = start(t, "bash")
	id = h.begin(bc + " -q")
	h.mode(id, inReadline)
	return h, id
}

// A program reading a line in readline is given lines: each pasted into
// readline and accepted, shown as stdin, with readline's echo of it gone.
func TestLinesToReadline(t *testing.T) {
	h, id := startBC(t)
	h.input(id, "1+2\n")
	until(h, func(Output) bool { return strings.Contains(h.stdout(id), "3") })
	// Lines it's given are its history.
	h.s.ProgramHistory(id)
	if e := until(h, func(History) bool { return true }); !slices.Contains(e.Entries, "1+2") {
		t.Errorf("history %q", e.Entries)
	}
	h.input(id, "2*21\nquit\n")
	e := h.exit(id)
	if got := h.out[id]["stdin"]; got != "1+2\r\n2*21\r\nquit\r\n" {
		t.Errorf("stdin %q", got)
	}
	if got := strings.ReplaceAll(escapes.ReplaceAllString(e.stdout, ""), "\r", ""); got != "3\n42\n" {
		t.Errorf("stdout %q", got)
	}
}

// Each line for readline is shown before the program's answer to it.
func TestLineBeforeAnswer(t *testing.T) {
	h, id := startBC(t)
	const n = 20
	h.input(id, strings.Repeat("6*7\n", n)+"quit\n")
	h.exit(id)
	got := ""
	for _, e := range logged[Output](h) {
		if text := strings.TrimSpace(escapes.ReplaceAllString(e.Data, "")); text != "" {
			got += text + "|"
		}
	}
	if want := strings.Repeat("6*7|42|", n) + "quit|"; got != want {
		t.Errorf("%q", got)
	}
}

const python = "/usr/bin/python3" // linked with GNU readline on Debian and Ubuntu

// needPython skips a test of what python does with readline loaded, unless
// condition, in python, holds too.
func needPython(t *testing.T, condition string) {
	t.Helper()
	if exec.Command(python, "-c", "import sys, readline; sys.exit(not ("+condition+"))").Run() != nil {
		t.Skip("no " + python + " with readline, and " + condition)
	}
}

// Lines pasted together wait for a program that takes a while over one.
func TestLinesWaitForSlowProgram(t *testing.T) {
	needReadline(t)
	needPython(t, "True")
	h := start(t, "bash")
	id := h.begin(python + ` -c 'import readline, time
for _ in range(3): print("got", input()); time.sleep(0.4)'`)
	h.mode(id, inReadline)
	h.input(id, "a\nb\nc\n")
	until(h, func(Output) bool { return strings.Contains(h.stdout(id), "got c") })
}

// A program with readline loaded that reads keys itself isn't in readline; nor
// is Python 3.13's REPL, which edits lines itself.
func TestKeysWithReadlineLoaded(t *testing.T) {
	for _, c := range []struct{ name, needs, args, input, want string }{
		{"cbreak", "True", ` -c 'import readline, tty, sys; tty.setcbreak(0); print("key", sys.stdin.read(1))'`, "k", "key k"},
		{"pyrepl", "sys.version_info >= (3, 13)", " -q", "\x04", ">>> "},
	} {
		t.Run(c.name, func(t *testing.T) {
			needPython(t, c.needs)
			h := start(t, "bash")
			id := h.begin(python + c.args)
			h.mode(id, readsKeys)
			time.Sleep(300 * time.Millisecond) // for a later Mode to say otherwise
			h.input(id, c.input)
			if e := h.exit(id); !strings.Contains(e.stdout, c.want) {
				t.Errorf("%+v", e)
			}
			if seen(h, inReadline) {
				t.Error("taken for readline")
			}
		})
	}
}
