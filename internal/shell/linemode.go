package shell

import (
	"bytes"
	"io"
	"strings"
	"time"

	"github.com/raggedy/console/internal/readline"
	"github.com/raggedy/console/internal/termios"
	"golang.org/x/sys/unix"
)

// The terminal's line discipline usually edits and echoes what's typed and
// turns ^C into a signal. Here the UI does those: it has a line editor of its
// own, and shows what's typed as input, not as the program's output. So the
// pty is in EXTPROC mode, made for this (telnet's linemode used it): the
// kernel still hands programs whole lines, and their modes read as they set
// them, but it doesn't echo, and leaves signals to us (interruptForeground).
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

// interrupt is ^C to command id: SIGINT to its terminal's foreground job, as
// the terminal would send, or with signals off (a program reading keys), the
// key itself. Like Input, only once the command has started.
func (s *Session) interrupt(id int) error {
	if err := s.checkStarted(id); err != nil {
		return err
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	s.mu.Lock()
	s.editor.queue = nil // as a terminal drops what's typed ahead
	s.mu.Unlock()
	tio, err := termios.Get(s.ptyFd)
	if err == nil && tio.Lflag&unix.ISIG != 0 && tio.Lflag&unix.EXTPROC != 0 {
		return s.driver.interrupt()
	}
	_, err = io.WriteString(s.ptmx, "\x03")
	return err
}

// lineEditor is input on its way to a line editor: readline, in the running
// command's program.
type lineEditor struct {
	id int // the command whose program reads lines in one, by poll; or 0
	// Input waiting for it, and the command that's for.
	queue    []queuedInput
	queueFor int
	// A line was sent, whose echo is to be dropped, until then.
	echoing   bool
	echoUntil time.Time
	outputAt  time.Time // when the terminal last had output
}

// queuedInput is input waiting its turn: a line, or other keys, sent as they
// are.
type queuedInput struct {
	text string
	line bool
}

// toLineEditor turns input for command id into lines for readline, if its
// program reads lines in it (see Mode.LineEditor): each line pasted into
// readline's line, as typed text, and accepted. A line is shown as stdin
// when it's sent, and readline's own echo of it is dropped (dropEcho).
//
// A program reads one line at a time and answers it before the next, so
// one line goes now and the rest wait, each until the one before has been
// answered (sendQueued). What follows the last newline (^D, say) waits
// with them. Not ok if the program doesn't read lines in readline, or
// there's no line in data.
func (s *Session) toLineEditor(id int, data string) (now string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ed := &s.editor
	end := strings.LastIndexByte(data, '\n')
	if ed.id != id || end < 0 {
		return "", false
	}
	if ed.queueFor != id { // left from a command that's gone
		ed.queue, ed.queueFor, ed.echoing = nil, id, false
	}
	for _, line := range strings.Split(data[:end], "\n") {
		ed.queue = append(ed.queue, queuedInput{text: line, line: true})
	}
	if rest := data[end+1:]; rest != "" {
		ed.queue = append(ed.queue, queuedInput{text: rest})
	}
	if !ed.echoing {
		now = s.nextQueued(id)
	}
	return now, true
}

// nextQueued takes the next input queued, and returns what to type for it.
// Called with s.mu held, and the pty written to before ptyMu is released.
func (s *Session) nextQueued(id int) string {
	ed := &s.editor
	if len(ed.queue) == 0 {
		return ""
	}
	q := ed.queue[0]
	ed.queue = ed.queue[1:]
	if !q.line {
		return q.text
	}
	if pgid, _ := s.foreground(); pgid != 0 {
		remember(pgid, q.text)
	}
	go s.emit(Event{Kind: Output, ID: id, Stream: "stdin", Data: q.text + "\r\n"})
	ed.echoing, ed.echoUntil = true, time.Now().Add(time.Second)
	return readline.Line(q.text)
}

// setLineEditor says whether command id's program reads lines in a line
// editor now, and if so, sends it the next one waiting. (While it works on
// one, it doesn't.)
func (s *Session) setLineEditor(id int, on bool) {
	s.mu.Lock()
	s.editor.id = 0
	if on {
		s.editor.id = id
	}
	waiting := on && s.editor.queueFor == id && len(s.editor.queue) > 0
	s.mu.Unlock()
	if waiting {
		s.sendQueued(id)
	}
}

// sendQueued sends the next line waiting for command id's line editor, once
// it's had its answer to the last: the echo of it is gone, readline has the
// terminal again, and output has been quiet a moment.
func (s *Session) sendQueued(id int) {
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	s.mu.Lock()
	var now string
	if ed := &s.editor; !ed.echoing && time.Since(ed.outputAt) >= 50*time.Millisecond {
		now = s.nextQueued(id)
	}
	s.mu.Unlock()
	if now != "" {
		io.WriteString(s.ptmx, now)
	}
}

// dropEcho drops readline's echo of the line last sent to it, up to the
// newline it ends it with when it accepts the line, from command id's
// terminal output; and returns the rest. It gives up after a second, in
// case an echo never comes.
func (s *Session) dropEcho(id int, data []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	ed := &s.editor
	ed.outputAt = time.Now()
	if !ed.echoing || id != s.running {
		return data
	}
	if time.Now().After(ed.echoUntil) {
		ed.echoing = false
		return data
	}
	i := bytes.IndexByte(data, '\n')
	if i < 0 {
		return nil
	}
	ed.echoing = false
	return data[i+1:]
}
