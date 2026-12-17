package shell

import (
	"bytes"
	"io"
	"os"
	"strings"
	"time"

	"github.com/raggedy/console/internal/readline"
	"golang.org/x/sys/unix"
)

// The terminal's line discipline usually edits and echoes what's typed and
// turns ^C into a signal. Here the UI does those: it has a line editor of its
// own, and shows what's typed as input, not as the program's output. So the
// pty is in EXTPROC mode, made for this (telnet's linemode used it): the
// kernel still hands programs whole lines, and their modes read as they set
// them, but it doesn't echo, and leaves signals to us (TIOCSIG).
//
// Packet mode (TIOCPKT) would also tell us when a program changes modes,
// rather than our polling, but its notices overtake output not yet read, so
// they can't be placed between commands: one comes before the command's
// start marker, and fish's line editor takes the terminal back before the
// end marker.

// takeLineDiscipline puts the pty, by its master, in EXTPROC mode.
func takeLineDiscipline(ptmx *os.File) error {
	fd := int(ptmx.Fd())
	tio, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return err
	}
	tio.Lflag |= unix.EXTPROC
	return unix.IoctlSetTermios(fd, unix.TCSETS, tio)
}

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

// interrupt is ^C to command id: SIGINT to its terminal's foreground job, as
// the terminal would send, or with signals off (a program reading keys), the
// key itself. Like Input, only once the command has started.
func (s *Session) interrupt(id int) error {
	s.mu.Lock()
	running, started := s.running, s.started
	s.mu.Unlock()
	if id == 0 || id != running {
		return ErrNotRunning
	}
	if started != id {
		return ErrNotStarted
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS)
	if err == nil && tio.Lflag&unix.ISIG != 0 && tio.Lflag&unix.EXTPROC != 0 {
		return unix.IoctlSetInt(s.ptyFd, unix.TIOCSIG, int(unix.SIGINT))
	}
	_, err = io.WriteString(s.ptmx, "\x03")
	return err
}

// toLineEditor turns input for command id into lines for readline, if its
// program reads lines in it (see Mode.LineEditor): each line pasted into
// readline's line, as typed text, and accepted. A line is shown as stdin
// when it's sent, and readline's own echo of it is dropped (dropEchoes).
//
// A program reads one line at a time and answers it before the next, so
// one line goes now and the rest wait, each until the one before has been
// answered (sendQueued). What follows the last newline (^D, say) waits
// with them. Not ok if the program doesn't read lines in readline, or
// there's no line in data.
func (s *Session) toLineEditor(id int, data string) (now string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	end := strings.LastIndexByte(data, '\n')
	if s.lineEditor != id || end < 0 {
		return "", false
	}
	if s.queuedFor != id { // left from a command that's gone
		s.queued, s.queuedFor, s.echoes = nil, id, 0
	}
	for _, line := range strings.Split(data[:end], "\n") {
		s.queued = append(s.queued, queuedInput{text: line, line: true})
	}
	if rest := data[end+1:]; rest != "" {
		s.queued = append(s.queued, queuedInput{text: rest})
	}
	if s.echoes == 0 {
		now = s.nextQueued(id)
	}
	return now, true
}

// queuedInput is input for a line editor, waiting its turn: a line, or
// other keys, sent as they are.
type queuedInput struct {
	text string
	line bool
}

// nextQueued takes the next of s.queued, and returns what to type for it.
// Called with s.mu held, and the pty written to before it's released.
func (s *Session) nextQueued(id int) string {
	if len(s.queued) == 0 {
		return ""
	}
	q := s.queued[0]
	s.queued = s.queued[1:]
	if !q.line {
		return q.text
	}
	if pgid, _ := s.foreground(); pgid != 0 {
		remember(pgid, q.text)
	}
	go s.emit(Event{Kind: Output, ID: id, Stream: "stdin", Data: q.text + "\r\n"})
	s.echoes = 1
	s.echoesUntil = time.Now().Add(time.Second)
	return readline.Line(q.text)
}

// sendQueued sends the next line waiting for command id's line editor, once
// it's had its answer to the last: the echo of it is gone, readline has the
// terminal again, and output has been quiet a moment. Poll calls it.
func (s *Session) sendQueued(id int) {
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	s.mu.Lock()
	var now string
	if s.lineEditor == id && s.echoes == 0 && time.Since(s.outputAt) >= 50*time.Millisecond {
		now = s.nextQueued(id)
	} else if s.lineEditor != id {
		s.queued = nil // it doesn't read lines anymore
	}
	s.mu.Unlock()
	if now != "" {
		io.WriteString(s.ptmx, now)
	}
}

// dropEchoes drops readline's echo of the line last sent to it, up to the
// newline it ends it with when it accepts the line, from command id's
// terminal output; and returns the rest. It gives up after a second, in
// case an echo never comes.
func (s *Session) dropEchoes(id int, data []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outputAt = time.Now()
	if s.echoes == 0 || id != s.running {
		return data
	}
	if time.Now().After(s.echoesUntil) {
		s.echoes = 0
		return data
	}
	i := bytes.IndexByte(data, '\n')
	if i < 0 {
		return nil
	}
	s.echoes = 0
	return data[i+1:]
}
