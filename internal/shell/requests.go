package shell

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
)

// History asks for the shell's history, answered by a History event. The
// shell answers between commands: asked while one runs, it answers once it
// has finished.
func (s *Shell) History() error {
	err := s.request("history")
	if err == ErrBusy {
		s.mu.Lock()
		s.historyLater = true
		s.mu.Unlock()
		return nil
	}
	return err
}

// Move goes back (or forward) through the directories the shell has been
// in, as fish's prevd and nextd (Alt-Left and Alt-Right) do, as no command:
// none is run, or added to history. Answered by a Dir event, with the
// directory it's in, moved or not. Not while a command runs.
func (s *Shell) Move(back bool) error {
	step := "next"
	if back {
		step = "prev"
	}
	return s.request("dir", step)
}

// GoTo goes to a folder, an absolute path, as cd does, but as no command, as
// Move does, which can then go back from it. Answered by a Dir event, with
// the directory the shell's in, moved or not. Not while a command runs.
func (s *Shell) GoTo(dir string) error {
	if !filepath.IsAbs(dir) || strings.ContainsRune(dir, 0) {
		return errors.New("not a folder's full path: " + strconv.Quote(dir))
	}
	return s.request("dir", dir)
}

// Variables asks for the shell's variables: those exported, and those set
// since its startup files ran. Answered by a Variables event. Not while a
// command runs.
func (s *Shell) Variables() error { return s.request("variables") }

// Complete asks for completions of the last word of before, a line up to
// the cursor, answered by a Completions event with the same req. The shell
// can't answer while a command runs.
func (s *Shell) Complete(req int, before string) error {
	if strings.ContainsRune(before, 0) {
		return errNUL
	}
	return s.driver.complete(req, before)
}

// request sends a request that isn't a command: its kind, then its
// arguments, as the shell reads them (see driver.send). The shell
// only reads it between commands, so it's refused while one runs.
func (s *Shell) request(fields ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requestLocked(fields...)
}

// requestLocked is request, with s.mu held.
func (s *Shell) requestLocked(fields ...string) error {
	if err := s.checkIdle(); err != nil {
		return err
	}
	return s.driver.send(fields...)
}
