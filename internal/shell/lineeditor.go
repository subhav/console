package shell

import (
	"bytes"
	"io"
	"strings"
	"time"

	"github.com/raggedy/console/internal/readline"
)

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

// toLineEditor queues input for command id as lines for readline, if its
// program reads lines in it (see Mode.LineEditor): each line pasted into
// readline's line, as typed text, and accepted. A line is shown as stdin
// when it's sent, and readline's own echo of it is dropped (dropEcho).
//
// A program reads one line at a time and answers it before the next, so
// one line goes now and the rest wait, each until the one before has been
// answered (sendQueued). What follows the last newline (^D, say) waits
// with them. Not ok if the program doesn't read lines in readline, or
// there's no line in data.
func (s *Session) toLineEditor(id int, data string) (ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ed := &s.editor
	end := strings.LastIndexByte(data, '\n')
	if ed.id != id || end < 0 {
		return false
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
	return true
}

// typeQueued types the next input queued for command id, unless the last line's
// echo is still to come. Called with ptyMu held.
func (s *Session) typeQueued(id int) error {
	s.mu.Lock()
	ed := &s.editor
	if ed.echoing || len(ed.queue) == 0 {
		s.mu.Unlock()
		return nil
	}
	q := ed.queue[0]
	ed.queue = ed.queue[1:]
	if q.line {
		ed.echoing, ed.echoUntil = true, time.Now().Add(time.Second)
	}
	s.mu.Unlock()
	if q.line {
		if pgid, _ := s.foreground(); pgid != 0 {
			remember(pgid, q.text)
		}
		// Shown before the program has it, and answers.
		s.emit(Output{ID: id, Stream: "stdin", Data: q.text + "\r\n"})
		q.text = readline.Line(q.text)
	}
	_, err := io.WriteString(s.ptmx, q.text)
	return err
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
	quiet := time.Since(s.editor.outputAt) >= 50*time.Millisecond
	s.mu.Unlock()
	if quiet {
		s.typeQueued(id)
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
