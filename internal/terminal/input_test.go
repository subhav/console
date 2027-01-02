//go:build unix

package terminal

import (
	"testing"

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
