package shell

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/raggedy/console/internal/readline"
	"golang.org/x/sys/unix"
)

// History asks for the shell's history, answered by a History event. The
// shell answers between commands: asked while one runs, it answers once it
// has finished.
func (s *Session) History() error {
	var err error
	if s.fish != nil {
		err = s.request("history")
	} else {
		err = s.bashHistory()
	}
	if err == ErrBusy {
		s.mu.Lock()
		s.historyLater = true
		s.mu.Unlock()
		return nil
	}
	return err
}

// ProgramHistory asks for the history of the program command in runs in
// its terminal's foreground (see programHistory), answered by a History
// event with its id.
func (s *Session) ProgramHistory(in int) error {
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if in == 0 || in != running {
		return ErrNotRunning
	}
	var entries []string
	if pgid, _ := s.foreground(); pgid != 0 {
		entries = programHistory(pgid)
	}
	s.emit(Event{Kind: History, ID: in, Entries: entries})
	return nil
}

// Move goes back (or forward) through the directories the shell has been
// in, as fish's prevd and nextd (Alt-Left and Alt-Right) do, as no command:
// none is run, or added to history. Answered by a Dir event, with the
// directory it's in, moved or not. Not while a command runs.
func (s *Session) Move(back bool) error {
	step := "next"
	if back {
		step = "prev"
	}
	if s.fish != nil {
		return s.request("dir", step)
	}
	return s.request("__rc_dir " + step + " </dev/null >/dev/null 2>&1\n")
}

// Complete asks for completions of the last word of before, a line up to
// the cursor, answered by a Completions event with the same req. With in 0,
// before is a command line, for the shell, which can't answer while a command
// runs. Otherwise it's a line typed to command in, completed by its program
// if that's waiting for a line in readline; it fails otherwise.
func (s *Session) Complete(req, in int, before string) error {
	if strings.ContainsRune(before, 0) {
		return errors.New("command contains a NUL byte")
	}
	if in != 0 {
		s.mu.Lock()
		running := s.running
		s.mu.Unlock()
		if in != running {
			return ErrNotRunning
		}
		return s.completeInProgram(req, before)
	}
	if s.fish != nil {
		return s.ask(Completions, req, "complete", strconv.Itoa(req), before)
	}
	return s.bashComplete(req, before)
}

// Suggest asks what to suggest for a command line being typed, with the
// cursor at its end, as fish's autosuggestions do: answered by a Suggestion
// event with the same req. Only fish suggests; bash's answer is always none.
func (s *Session) Suggest(req int, line string) error {
	if strings.ContainsRune(line, 0) {
		return errors.New("command contains a NUL byte")
	}
	if s.fish == nil {
		go s.emit(Event{Kind: Suggestion, Req: req})
		return nil
	}
	return s.fishSuggest(req, line)
}

var ErrNoPrompt = errors.New("the running program isn't waiting for a line in readline")

// completeInProgram asks readline in the foreground program for completions,
// through the terminal (see package readline), without showing the exchange.
func (s *Session) completeInProgram(id int, before string) error {
	pgid, ok := s.foreground()
	tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS)
	if !ok || pgid == 0 || err != nil || !readline.Modes(tio) || !readline.InUse(pgid) {
		return ErrNoPrompt
	}
	marker := make([]byte, 8)
	rand.Read(marker)
	c := readline.NewCompletion("__rc_" + hex.EncodeToString(marker))

	s.mu.Lock()
	if s.capture != nil {
		s.mu.Unlock()
		return ErrBusy
	}
	s.capture, s.captureID = c, s.running
	s.mu.Unlock()

	go func() {
		s.ptyMu.Lock()
		if _, err := io.WriteString(s.ptmx, c.Request(before)); err == nil {
			select {
			case <-c.Done():
			case <-time.After(2 * time.Second):
			case <-s.stop:
			}
		}
		s.ptyMu.Unlock()
		s.mu.Lock()
		s.capture = nil
		s.mu.Unlock()

		matches := c.Matches()
		items := make([]Completion, 0, len(matches))
		for _, m := range matches {
			// Readline programs mostly append nothing (python adds "(" to callables).
			items = append(items, Completion{Label: m, Insert: m, NoSpace: true})
		}
		s.emit(Event{Kind: Completions, Req: id, Word: readline.Word(before, matches), Items: items})
	}()
	return nil
}

// captured hands output of a command to the capture, if one is under way.
func (s *Session) captured(id int, data []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.capture == nil || id != s.captureID {
		return false
	}
	s.capture.Write(data)
	return true
}

// request sends a request that isn't a command: a line for bash, or fields
// for fish. The shell only reads it between commands, so it's refused while
// one runs.
func (s *Session) request(fields ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session is closed")
	}
	if s.running != 0 {
		return ErrBusy
	}
	if s.fish != nil {
		return s.fishRequest(fields...)
	}
	_, err := io.WriteString(s.req, fields[0])
	return err
}
