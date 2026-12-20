package shell

import (
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Fish serves requests in a loop: see server.fish.

//go:embed server.fish
var fishScript string

// A config that runs fish again, as one that has bash load ~/.profile and
// then execs fish does, leaves server.fish behind: the new fish has none of
// the first one's arguments. It keeps the environment, though, and so the
// hook below, a vendor_conf.d file found through XDG_DATA_DIRS: at the
// first prompt, if server.fish hasn't loaded, it loads it.

// fishHook is the hook's file; %s is server.fish's path, quoted.
const fishHook = `# Raggedy Console: loads its command server in a fish started again without
# it, as by a config that has bash load ~/.profile and execs fish.
if set -q RAGGEDY_NONCE; and status is-interactive
    function __rc_late -S --on-event fish_prompt
        functions -e __rc_late
        functions -q __rc_send; and return
        set -g __rc_late
        source %s
    end
end
`

// fishCommand is fish, to serve over ch: fds 0 and 1 are the terminal, 2
// commands' stderr, 3 for responses and 4 for requests. server.fish is the
// init command, run after the user's config files (read from a descriptor,
// as bash's is, it was found empty when the server ran in a console session
// on some systems); its hook, a file in dir, has fish load it again
// should a config exec fish.
func fishCommand(shell string, ch channel, env []string, dir string) (*exec.Cmd, error) {
	if err := fishFiles(dir, fishScript); err != nil {
		return nil, err
	}
	cmd := exec.Command(shell, "--login", "--init-command", fishScript)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = ch.tty, ch.tty, ch.stderr
	cmd.ExtraFiles = []*os.File{ch.responses, ch.requests}
	cmd.Env = fishEnv(env, dir)
	return cmd, nil
}

// fishFiles writes script, the server, and the hook for it into dir, for
// fishEnv.
func fishFiles(dir, script string) error {
	confd := filepath.Join(dir, "fish", "vendor_conf.d")
	if err := os.MkdirAll(confd, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "server.fish")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		return err
	}
	hook := strings.Replace(fishHook, "%s", fishQuote(path), 1)
	return os.WriteFile(filepath.Join(confd, "raggedy-console.fish"), []byte(hook), 0o600)
}

// fishEnv has fish find the hook in dir: dir comes first in XDG_DATA_DIRS,
// which server.fish puts back as it was, in RAGGEDY_XDG_DATA_DIRS if it
// was set.
func fishEnv(env []string, dir string) []string {
	dirs, set := "", false
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "XDG_DATA_DIRS="); ok {
			dirs, set = v, true
		}
	}
	env = withoutVars(env, "XDG_DATA_DIRS", "RAGGEDY_XDG_DATA_DIRS")
	if set {
		env = append(env, "RAGGEDY_XDG_DATA_DIRS="+dirs)
	}
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share" // the XDG default
	}
	return append(env, "XDG_DATA_DIRS="+dir+":"+dirs)
}

// fishQuote quotes s for fish.
func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(s) + "'"
}

// externalModes undoes what fish's line editor does to the terminal's
// modes, as fish does for the commands it runs (term_fix_shell_modes and
// term_fix_external_modes): for those commands start with when server.fish
// loads late, with the line editor's modes in place.
func externalModes(tio *unix.Termios) *unix.Termios {
	if tio == nil {
		return nil
	}
	t := *tio
	t.Lflag = (t.Lflag | unix.ECHO | unix.ICANON | unix.IEXTEN) &^ unix.FLUSHO
	t.Iflag = (t.Iflag | unix.ICRNL) &^ unix.INLCR
	t.Cc[unix.VSUSP] = 'Z' & 0x1f
	t.Cc[unix.VQUIT] = '\\' & 0x1f
	return &t
}

// requestKey is bound to the function that serves requests from fish's
// line editor (see server.fish). It's one of Unicode's private use
// characters, which fish reads as a key, as typed, without any escape
// sequence of a terminal.
const requestKey = "\U000F6973"

// fishRequest sends fish a request. s.mu is held.
func (s *Session) fishRequest(fields ...string) error {
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(f)
		b.WriteByte(0)
	}
	_, err := s.req.WriteString(b.String())
	return err
}

// fishCompletions makes Completions of fish's candidates: the candidates,
// then each quoted to insert, then their descriptions.
func fishCompletions(fields []string) []Completion {
	n := len(fields) / 3
	items := make([]Completion, 0, n)
	for i := range n {
		label := fields[i]
		items = append(items, Completion{
			Label:  label,
			Insert: fields[n+i],
			Detail: fields[2*n+i],
			// Fish doesn't say, but these are words with more to come: a
			// directory, an option's "=", a "user@".
			NoSpace: strings.HasSuffix(label, "/") || strings.HasSuffix(label, "=") ||
				strings.HasSuffix(label, "@") || strings.HasSuffix(label, ":"),
		})
	}
	return items
}

// fishState is what a session keeps for fish, and not for bash: what fish
// is working out (completions and suggestions, one at a time) and a
// command waiting for those to be dropped, and what it says as it runs.
// Guarded by Session.mu.
type fishState struct {
	// Completions and suggestions fish is working out, oldest first, and a
	// command run asked for meanwhile, which waits while fish is
	// interrupted to drop them (see fishRun).
	asked       []fishAsk
	runLater    *runLater
	cancelTimer *time.Timer
	// Fish works out one suggestion at a time; while it does, only the
	// latest of those asked for since waits (see fishSuggest).
	suggesting  bool
	nextSuggest *suggestion
	runAt       time.Time // when the running command was sent
	exitCode    *int      // the status fish 3 exits with, if it said
}

// fishRun asks fish to run a command, once it has dropped what it was
// asked, if anything. s.mu is held.
func (s *Session) fishRun(id int, command string) error {
	if len(s.fish.asked) > 0 {
		s.interruptAsked(id, command)
		return nil
	}
	s.fish.runAt = time.Now()
	return s.fishRequest("run", strconv.Itoa(id), command)
}

// fishSuggest asks fish for a suggestion (see Suggest).
func (s *Session) fishSuggest(req int, line string) error {
	// One is asked for at each key typed, and fish works them out one at a
	// time, each taking a while where commands are many or slow to list
	// (Windows' on WSL): queued, they'd hold up the command run after.
	s.mu.Lock()
	if s.fish.suggesting {
		if old := s.fish.nextSuggest; old != nil {
			go s.emit(Event{Kind: Suggestion, Req: old.id})
		}
		s.fish.nextSuggest = &suggestion{req, line}
		s.mu.Unlock()
		return nil
	}
	s.fish.suggesting = true
	s.mu.Unlock()
	err := s.ask(Suggestion, req, "suggest", strconv.Itoa(req), line)
	if err != nil {
		s.mu.Lock()
		s.fish.suggesting = false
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
	s.fish.runLater = &runLater{id, command}
	// Fish leads its process group, which holds what it runs for itself,
	// but not the commands it runs, each of which has its own.
	syscall.Kill(-s.cmd.Process.Pid, syscall.SIGINT)
	s.fish.cancelTimer = time.AfterFunc(askTimeout, s.askedDropped)
}

// askedDropped answers, with nothing, what fish was asked and dropped, and
// sends the command that was waiting for that.
func (s *Session) askedDropped() {
	s.mu.Lock()
	r := s.fish.runLater
	if r == nil {
		s.mu.Unlock()
		return
	}
	s.fish.runLater = nil
	s.fish.cancelTimer.Stop()
	dropped := s.fish.asked
	s.fish.asked = nil
	if s.fish.nextSuggest != nil {
		dropped = append(dropped, fishAsk{Suggestion, s.fish.nextSuggest.id})
	}
	s.fish.suggesting, s.fish.nextSuggest = false, nil
	if !s.closed {
		s.fishRequest("run", strconv.Itoa(r.id), r.command)
		s.fish.runAt = time.Now()
	}
	s.mu.Unlock()
	for _, a := range dropped {
		s.emit(Event{Kind: a.kind, Req: a.id})
	}
}

// answered takes what fish has answered off s.fish.asked.
func (s *Session) answered(kind EventKind, id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.fish.asked {
		if a == (fishAsk{kind, id}) {
			s.fish.asked = slices.Delete(s.fish.asked, i, i+1)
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
	next := s.fish.nextSuggest
	s.fish.suggesting, s.fish.nextSuggest = false, nil
	s.mu.Unlock()
	if next != nil && s.Suggest(next.id, next.line) != nil {
		s.emit(Event{Kind: Suggestion, Req: next.id})
	}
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
	s.fish.asked = append(s.fish.asked, fishAsk{kind, id})
	return nil
}
