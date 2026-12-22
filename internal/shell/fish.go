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

// launch is fish, to serve, with fds as zsh's. server.fish is the
// init command, run after the user's config files (read from a descriptor,
// as bash's is, it was found empty when the server ran in a console session
// on some systems); its hook, a file in dir, has fish load it again
// should a config exec fish.
func (*fishDriver) launch(l launch) (*exec.Cmd, error) {
	if err := fishFiles(l.dir, fishScript); err != nil {
		return nil, err
	}
	cmd := exec.Command(l.path, "--login", "--init-command", fishScript)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.tty, l.tty, l.stderr
	cmd.ExtraFiles = []*os.File{l.responses, l.requests}
	cmd.Env = fishEnv(l.serverEnv(), l.dir)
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

// send sends fish a request, as fields. s.mu is held.
func (f *fishDriver) send(fields ...string) error {
	var b strings.Builder
	for _, field := range fields {
		b.WriteString(field)
		b.WriteByte(0)
	}
	_, err := f.s.req.WriteString(b.String())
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

// fishDriver is fish serving a session: what fish is working out
// (completions and suggestions, one at a time) and a command waiting for
// those to be dropped, and what it says as it runs. Guarded by Session.mu.
type fishDriver struct {
	baseDriver
	// Completions and suggestions fish is working out, oldest first, and a
	// command run asked for meanwhile, which waits while fish is
	// interrupted to drop them (see run).
	asked       []fishAsk
	runLater    *runLater
	cancelTimer *time.Timer
	// Fish works out one suggestion at a time; while it does, only the
	// latest of those asked for since waits (see suggest).
	suggesting  bool
	nextSuggest *suggestion
	runAt       time.Time // when the running command was sent
	exitStatus  *int      // the status fish 3 exits with, if it said
}

// run asks fish to run a command, once it has dropped what it was
// asked, if anything. f.s.mu is held.
func (f *fishDriver) run(id int, command string) error {
	if len(f.asked) > 0 {
		f.interruptAsked(id, command)
		return nil
	}
	f.runAt = time.Now()
	return f.send("run", strconv.Itoa(id), command)
}

// suggest asks fish for a suggestion.
func (f *fishDriver) suggest(req int, line string) error {
	// One is asked for at each key typed, and fish works them out one at a
	// time, each taking a while where commands are many or slow to list
	// (Windows' on WSL): queued, they'd hold up the command run after.
	f.s.mu.Lock()
	if f.suggesting {
		if old := f.nextSuggest; old != nil {
			go f.s.emit(Event{Kind: Suggestion, Req: old.id})
		}
		f.nextSuggest = &suggestion{req, line}
		f.s.mu.Unlock()
		return nil
	}
	f.suggesting = true
	f.s.mu.Unlock()
	err := f.ask(Suggestion, req, "suggest", strconv.Itoa(req), line)
	if err != nil {
		f.s.mu.Lock()
		f.suggesting = false
		f.s.mu.Unlock()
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
// long. f.s.mu is held.
func (f *fishDriver) interruptAsked(id int, command string) {
	f.runLater = &runLater{id, command}
	// Fish leads its process group, which holds what it runs for itself,
	// but not the commands it runs, each of which has its own.
	syscall.Kill(-f.s.shell.Process.Pid, syscall.SIGINT)
	f.cancelTimer = time.AfterFunc(askTimeout, f.askedDropped)
}

// askedDropped answers, with nothing, what fish was asked and dropped, and
// sends the command that was waiting for that.
func (f *fishDriver) askedDropped() {
	f.s.mu.Lock()
	r := f.runLater
	if r == nil {
		f.s.mu.Unlock()
		return
	}
	f.runLater = nil
	f.cancelTimer.Stop()
	dropped := f.asked
	f.asked = nil
	if f.nextSuggest != nil {
		dropped = append(dropped, fishAsk{Suggestion, f.nextSuggest.id})
	}
	f.suggesting, f.nextSuggest = false, nil
	if !f.s.closed {
		f.send("run", strconv.Itoa(r.id), r.command)
		f.runAt = time.Now()
	}
	f.s.mu.Unlock()
	for _, a := range dropped {
		f.s.emit(Event{Kind: a.kind, Req: a.id})
	}
}

// answered takes what fish has answered off asked.
func (f *fishDriver) answered(kind EventKind, id int) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	for i, a := range f.asked {
		if a == (fishAsk{kind, id}) {
			f.asked = slices.Delete(f.asked, i, i+1)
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
func (f *fishDriver) suggested() {
	f.s.mu.Lock()
	next := f.nextSuggest
	f.suggesting, f.nextSuggest = false, nil
	f.s.mu.Unlock()
	if next != nil && f.s.Suggest(next.id, next.line) != nil {
		f.s.emit(Event{Kind: Suggestion, Req: next.id})
	}
}

// ask sends fish a request answered by an event of kind with id, which
// a command run before it's answered can interrupt (see interruptAsked).
func (f *fishDriver) ask(kind EventKind, id int, fields ...string) error {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	if f.s.closed {
		return errors.New("session is closed")
	}
	if f.s.running != 0 {
		return ErrBusy
	}
	if err := f.send(fields...); err != nil {
		return err
	}
	f.asked = append(f.asked, fishAsk{kind, id})
	return nil
}

// ready: fish's startup files have run. Fish 3 serves from its line
// editor, which has changed the modes (see server.fish): they go back to
// those saved as its server loaded.
func (f *fishDriver) ready() { f.s.resetModes() }

// quiet: its line editor's drawing, as it serves from there.
func (*fishDriver) quiet() bool { return true }

// complete asks fish for completions.
func (f *fishDriver) complete(req int, before string) error {
	return f.ask(Completions, req, "complete", strconv.Itoa(req), before)
}

func (f *fishDriver) exitCode() (int, bool) {
	if f.exitStatus == nil {
		return 0, false
	}
	return *f.exitStatus, true
}

// control handles fish's own responses: as its server loads, after it's
// interrupted, from its line editor, and its answers.
func (f *fishDriver) control(kind string, in *responses) error {
	s := f.s
	switch kind {
	case "modes", "latemodes": // as its server loads: answered once saved
		s.saveModes()
		if kind == "latemodes" {
			s.mu.Lock()
			s.modes = externalModes(s.modes)
			s.mu.Unlock()
		}
		s.mu.Lock()
		s.req.Write([]byte{0})
		s.mu.Unlock()
	case "interrupted": // serving again after SIGINT
		s.resetModes()
		// What it was asked before now it skips; Go answers it.
		s.mu.Lock()
		if !s.closed {
			f.send("resume")
		}
		s.mu.Unlock()
		f.askedDropped()
	case "key": // at its line editor's prompt: to serve
		s.typeKey(requestKey)
	case "exit": // fish 3, exiting
		codeStr, err := in.field()
		if err != nil {
			return err
		}
		if code, err := strconv.Atoi(codeStr); err == nil {
			s.mu.Lock()
			f.exitStatus = &code
			s.mu.Unlock()
		}
	case "elapsed": // as a command finishes
		s.mu.Lock()
		ms := time.Since(f.runAt).Milliseconds()
		s.req.WriteString(strconv.FormatInt(ms, 10) + "\x00")
		s.mu.Unlock()
	case "fishhistory":
		entries, err := in.fields()
		if err != nil {
			return err
		}
		slices.Reverse(entries) // fish gives the newest first
		s.emit(Event{Kind: History, Entries: entries})
	case "suggestion":
		idStr, _ := in.field()
		text, err := in.field()
		if err != nil {
			return err
		}
		id, _ := strconv.Atoi(idStr)
		f.answered(Suggestion, id)
		s.emit(Event{Kind: Suggestion, Req: id, Data: text})
		f.suggested()
	case "candidates":
		idStr, _ := in.field()
		word, _ := in.field()
		id, _ := strconv.Atoi(idStr)
		items, err := in.fields()
		if err != nil {
			return err
		}
		f.answered(Completions, id)
		s.emit(Event{Kind: Completions, Req: id, Word: word, Items: fishCompletions(items)})
	}
	return nil
}
