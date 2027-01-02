//go:build unix

package shell

import (
	"strings"

	"golang.org/x/sys/unix"
)

// The terminal's line discipline usually edits and echoes what's typed and
// turns ^C into a signal. Here the UI does those: it has a line editor of its
// own, and shows what's typed as input, not as the program's output. So the
// pty is in EXTPROC mode, made for this (telnet's linemode used it): the
// kernel still hands programs whole lines, and their modes read as they set
// them, but it doesn't echo, and leaves signals to us (signalForeground).
//
// Packet mode (TIOCPKT) would also tell us when a program changes modes,
// rather than our polling, but its notices overtake output not yet read, so
// they can't be placed between commands: one comes before the command's
// start marker, and fish's line editor takes the terminal back before the
// end marker.

// echoOf is how the terminal, with modes tio, would show data typed to it:
// nothing with echo off (a password, or a program that shows keys itself);
// otherwise its text, with newlines as output shows them. Control characters
// (^C, ^D) aren't text, and aren't shown.
func echoOf(data string, tio *unix.Termios) string {
	if tio.Lflag&unix.ECHO == 0 {
		return ""
	}
	crlf := tio.Oflag&unix.OPOST != 0 && tio.Oflag&unix.ONLCR != 0
	var b []byte
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c == '\n', c == '\r' && tio.Iflag&unix.ICRNL != 0:
			if crlf {
				b = append(b, '\r')
			}
			b = append(b, '\n')
		case c == '\t' || c >= 0x20 && c != 0x7f:
			b = append(b, c)
		}
	}
	return string(b)
}

// mapInput maps carriage returns and newlines in input as the terminal's
// input modes say (ICRNL, INLCR, IGNCR), which the kernel leaves to us in
// EXTPROC mode: Enter, sent as a terminal sends it ("\r"), reaches a program
// as "\n" unless it asked otherwise.
func mapInput(data string, tio *unix.Termios) string {
	icrnl, inlcr, igncr := tio.Iflag&unix.ICRNL != 0, tio.Iflag&unix.INLCR != 0, tio.Iflag&unix.IGNCR != 0
	if !icrnl && !inlcr && !igncr || !strings.ContainsAny(data, "\r\n") {
		return data
	}
	b := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		switch c := data[i]; {
		case c == '\r' && igncr:
		case c == '\r' && icrnl:
			b = append(b, '\n')
		case c == '\n' && inlcr:
			b = append(b, '\r')
		default:
			b = append(b, c)
		}
	}
	return string(b)
}

// signalOf is the signal a key typed to a terminal with modes tio sends (^C,
// ^\ or ^Z, unless changed), or 0. Programs that read keys may leave the
// terminal its signals: readline does, as in a shell run in ours, and irb.
func signalOf(key string, tio *unix.Termios) unix.Signal {
	if tio.Lflag&unix.ISIG == 0 || len(key) != 1 || key[0] == 0 { // 0 is for none
		return 0
	}
	switch key[0] {
	case tio.Cc[unix.VINTR]:
		return unix.SIGINT
	case tio.Cc[unix.VQUIT]:
		return unix.SIGQUIT
	case tio.Cc[unix.VSUSP]:
		return unix.SIGTSTP
	}
	return 0
}
