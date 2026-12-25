package shell

import (
	"crypto/rand"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/raggedy/console/internal/readline"
	"github.com/raggedy/console/internal/termios"
)

// History asks for the shell's history, answered by a History event. The
// shell answers between commands: asked while one runs, it answers once it
// has finished.
func (s *Session) History() error {
	err := s.request("history")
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
	if err := s.checkStarted(in); err == ErrNotRunning {
		return err
	}
	var entries []string
	if pgid, _ := s.foreground(); pgid != 0 {
		entries = programHistory(pgid)
	}
	s.emit(History{ID: in, Entries: entries})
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
	return s.request("dir", step)
}

// GoTo goes to a folder, an absolute path, as cd does, but as no command, as
// Move does, which can then go back from it. Answered by a Dir event, with
// the directory the shell's in, moved or not. Not while a command runs.
func (s *Session) GoTo(dir string) error {
	if !filepath.IsAbs(dir) || strings.ContainsRune(dir, 0) {
		return errors.New("not a folder's full path: " + strconv.Quote(dir))
	}
	return s.request("dir", dir)
}

// Variables asks for the shell's variables: those exported, and those set
// since its startup files ran. Answered by a Variables event. Not while a
// command runs.
func (s *Session) Variables() error { return s.request("variables") }

// Complete asks for completions of the last word of before, a line up to
// the cursor, answered by a Completions event with the same req. With in 0,
// before is a command line, for the shell, which can't answer while a command
// runs. Otherwise it's a line typed to command in, completed by its program
// if that's waiting for a line in readline; it fails otherwise.
func (s *Session) Complete(req, in int, before string) error {
	if strings.ContainsRune(before, 0) {
		return errNUL
	}
	if in != 0 {
		if err := s.checkStarted(in); err == ErrNotRunning {
			return err
		}
		return s.completeInProgram(req, before)
	}
	return s.driver.complete(req, before)
}

// Suggest asks what to suggest for a command line being typed, with the
// cursor at its end, as fish's autosuggestions do: answered by a Suggestion
// event with the same req. Only fish suggests; other shells' answer is always none.
func (s *Session) Suggest(req int, line string) error {
	if strings.ContainsRune(line, 0) {
		return errNUL
	}
	return s.driver.suggest(req, line)
}

var ErrNoPrompt = errors.New("the running program isn't waiting for a line in readline")

// completeInProgram asks readline in the foreground program for completions,
// through the terminal (see package readline), without showing the exchange.
func (s *Session) completeInProgram(req int, before string) error {
	pgid, ok := s.foreground()
	tio, err := termios.Get(s.ptyFd)
	if !ok || pgid == 0 || err != nil || !readline.Modes(tio) || !readline.InUse(pgid) {
		return ErrNoPrompt
	}
	c := readline.NewCompletion("__rc_" + rand.Text())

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
		s.emit(Completions{Req: req, Word: readline.Word(before, matches), Items: items})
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

// request sends a request that isn't a command: its kind, then its
// arguments, as the shell reads them (see driver.send). The shell
// only reads it between commands, so it's refused while one runs.
func (s *Session) request(fields ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requestLocked(fields...)
}

// requestLocked is request, with s.mu held.
func (s *Session) requestLocked(fields ...string) error {
	if err := s.checkIdle(); err != nil {
		return err
	}
	return s.driver.send(fields...)
}
