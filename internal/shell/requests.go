package shell

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/raggedy/console/internal/readline"
	"golang.org/x/sys/unix"
)

// History asks for the shell's history, answered by a History event. The
// shell answers between commands: asked while one runs, it answers once it
// has finished.
func (s *Session) History() error {
	var err error
	if s.fish {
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
	if s.fish {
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
	if s.fish {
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
	if !s.fish {
		go s.emit(Event{Kind: Suggestion, Req: req})
		return nil
	}
	// One is asked for at each key typed, and fish works them out one at a
	// time, each taking a while where commands are many or slow to list
	// (Windows' on WSL): queued, they'd hold up the command run after.
	s.mu.Lock()
	if s.suggesting {
		if old := s.nextSuggest; old != nil {
			go s.emit(Event{Kind: Suggestion, Req: old.id})
		}
		s.nextSuggest = &suggestion{req, line}
		s.mu.Unlock()
		return nil
	}
	s.suggesting = true
	s.mu.Unlock()
	err := s.ask(Suggestion, req, "suggest", strconv.Itoa(req), line)
	if err != nil {
		s.mu.Lock()
		s.suggesting = false
		s.mu.Unlock()
	}
	return err
}

// fishAsk is a completion or suggestion asked of fish.
type fishAsk struct {
	kind EventKind // Completions or Suggestion
	id   int
}

// runLater is a command to run once fish has dropped what it was asked.
type runLater struct {
	id      int
	command string
}

// askTimeout is how long a command waits for fish to be interrupted.
const askTimeout = 2 * time.Second

// interruptAsked interrupts fish, which is working out completions or
// suggestions, before command id runs: they're for a command line that's
// now been run, and they can take seconds (Tab on an empty line, where
// commands are many or slow to list). Fish, interrupted, drops all it was
// doing and says so as it serves again (see server.fish); only then is the
// command sent, which the interrupt would otherwise risk catching. A fish
// that handles SIGINT itself, and isn't interrupted, is waited for only so
// long. s.mu is held.
func (s *Session) interruptAsked(id int, command string) {
	s.runLater = &runLater{id, command}
	// Fish leads its process group, which holds what it runs for itself,
	// but not the commands it runs, each of which has its own.
	syscall.Kill(-s.cmd.Process.Pid, syscall.SIGINT)
	s.cancelTimer = time.AfterFunc(askTimeout, s.askedDropped)
}

// askedDropped answers, with nothing, what fish was asked and dropped, and
// sends the command that was waiting for that.
func (s *Session) askedDropped() {
	s.mu.Lock()
	r := s.runLater
	if r == nil {
		s.mu.Unlock()
		return
	}
	s.runLater = nil
	s.cancelTimer.Stop()
	dropped := s.asked
	s.asked = nil
	if s.nextSuggest != nil {
		dropped = append(dropped, fishAsk{Suggestion, s.nextSuggest.id})
	}
	s.suggesting, s.nextSuggest = false, nil
	if !s.closed {
		s.fishRequest("run", strconv.Itoa(r.id), r.command)
		s.runAt = time.Now()
	}
	s.mu.Unlock()
	for _, a := range dropped {
		s.emit(Event{Kind: a.kind, Req: a.id})
	}
}

// answered takes what fish has answered off s.asked.
func (s *Session) answered(kind EventKind, id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.asked {
		if a == (fishAsk{kind, id}) {
			s.asked = slices.Delete(s.asked, i, i+1)
			return
		}
	}
}

// suggestion is a request for a suggestion waiting its turn.
type suggestion struct {
	id   int
	line string
}

// suggested asks for the suggestion that waited for the last, if any.
func (s *Session) suggested() {
	s.mu.Lock()
	next := s.nextSuggest
	s.suggesting, s.nextSuggest = false, nil
	s.mu.Unlock()
	if next != nil && s.Suggest(next.id, next.line) != nil {
		s.emit(Event{Kind: Suggestion, Req: next.id})
	}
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
	if s.fish {
		return s.fishRequest(fields...)
	}
	_, err := io.WriteString(s.req, fields[0])
	return err
}

// ask sends fish a request answered by an event of kind with id, which
// a command run before it's answered can interrupt (see interruptAsked).
func (s *Session) ask(kind EventKind, id int, fields ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session is closed")
	}
	if s.running != 0 {
		return ErrBusy
	}
	if err := s.fishRequest(fields...); err != nil {
		return err
	}
	s.asked = append(s.asked, fishAsk{kind, id})
	return nil
}
