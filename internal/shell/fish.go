package shell

import (
	_ "embed"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed server.fish
var fishScript string

// fishDriver is fish: it reads requests in a loop (see
// server.fish). Guarded by Shell.mu.
type fishDriver struct {
	baseDriver
	// Completions and suggestions fish is working out, oldest first, of
	// which one suggestion at most: the latest asked for since waits for that.
	asked       []fishAsk
	nextSuggest *fishAsk
	// A command run meanwhile, which waits while fish is interrupted to drop
	// them (see run).
	runLater    *runLater
	cancelTimer *time.Timer
	runAt       time.Time // when the running command was sent
	exitStatus  *int      // the status fish 3 exits with, if it said
}

// fishAsk is a request for completions or a suggestion.
type fishAsk struct {
	kind string // "complete" or "suggest"
	req  int
	line string
}

// none is the answer if fish has none.
func (a fishAsk) none() Event {
	if a.kind == "complete" {
		return Completions{Req: a.req}
	}
	return Suggestion{Req: a.req}
}

// runLater is a command to run once fish has dropped what it was asked.
type runLater struct {
	id      int
	command string
}

// launch is fish, to serve, with fds as zsh's. server.fish is the init
// command, run after the user's config files.
func (f *fishDriver) launch(l launch) (*exec.Cmd, error) {
	cmd := exec.Command(l.path, "--login", "--init-command", fishScript)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.tty, l.tty, l.stderr
	cmd.Env = l.serverEnv()
	if err := f.givePipes(cmd, l); err != nil {
		return nil, err
	}
	return cmd, f.send(l.nonce)
}

// ready: fish's startup files have run. Fish 3 serves from its line
// editor, which has changed the modes (see server.fish): they go back to
// those saved as its server loaded.
func (f *fishDriver) ready() { f.s.resetModes() }

// quiet: its line editor's drawing, as it serves from there.
func (*fishDriver) quiet() bool { return true }

func (f *fishDriver) exitCode() (int, bool) {
	if f.exitStatus == nil {
		return 0, false
	}
	return *f.exitStatus, true
}

func (f *fishDriver) send(fields ...string) error { return writeFields(f.s.req, fields...) }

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
	syscall.Kill(-f.s.cmd.Process.Pid, syscall.SIGINT)
	// If it had just answered, and was about to wait for a request, it sees
	// the interrupt only once it has read one, which it then drops: this one,
	// which asks nothing, not the command.
	f.send("wake")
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
		dropped = append(dropped, *f.nextSuggest)
		f.nextSuggest = nil
	}
	if !f.s.closed {
		f.send("run", strconv.Itoa(r.id), r.command)
		f.runAt = time.Now()
	}
	f.s.mu.Unlock()
	for _, a := range dropped {
		f.s.emit(a.none())
	}
}

// ask sends fish a request for completions or a suggestion, which a command
// run before it's answered can interrupt (see interruptAsked). f.s.mu is held.
func (f *fishDriver) ask(a fishAsk) error {
	err := f.s.requestLocked(a.kind, strconv.Itoa(a.req), a.line)
	if err == nil {
		f.asked = append(f.asked, a)
	}
	return err
}

func (f *fishDriver) complete(req int, before string) error {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	return f.ask(fishAsk{"complete", req, before})
}

// suggest asks fish for a suggestion. One is asked for at each key typed, and
// each can take fish a while, where commands are many or slow to list (Windows'
// on WSL): queued, they'd hold up the command run after.
func (f *fishDriver) suggest(req int, line string) error {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	next := fishAsk{"suggest", req, line}
	if !slices.ContainsFunc(f.asked, func(a fishAsk) bool { return a.kind == "suggest" }) {
		return f.ask(next)
	}
	if overtaken := f.nextSuggest; overtaken != nil {
		go f.s.emit(overtaken.none())
	}
	f.nextSuggest = &next
	return nil
}

// answered takes a request fish has answered off asked, and after a
// suggestion, asks for the next.
func (f *fishDriver) answered(kind string, req int) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	i := slices.IndexFunc(f.asked, func(a fishAsk) bool { return a.kind == kind && a.req == req })
	if i < 0 {
		return
	}
	f.asked = slices.Delete(f.asked, i, i+1)
	if next := f.nextSuggest; kind == "suggest" && next != nil {
		f.nextSuggest = nil
		if f.ask(*next) != nil {
			go f.s.emit(next.none())
		}
	}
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

// control handles fish's own responses: as its server loads, after it's
// interrupted, from its line editor, and its answers.
func (f *fishDriver) control(kind string, in *responses) Event {
	s := f.s
	switch kind {
	case "modes": // as its server loads: answered once saved
		s.saveModes()
		s.mu.Lock()
		f.send("")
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
		if key := in.field(); in.err == nil {
			s.typeText(key)
		}
	case "exit": // fish 3, exiting
		code := in.number()
		if in.err == nil {
			s.mu.Lock()
			f.exitStatus = &code
			s.mu.Unlock()
		}
	case "elapsed": // as a command finishes
		s.mu.Lock()
		f.send(strconv.FormatInt(time.Since(f.runAt).Milliseconds(), 10))
		s.mu.Unlock()
	case "fishhistory":
		entries := in.fields()
		slices.Reverse(entries)
		return History{Entries: entries}
	case "suggestion":
		req, line := in.number(), in.field()
		f.answered("suggest", req)
		return Suggestion{Req: req, Line: line}
	case "candidates":
		req, word, items := in.number(), in.field(), in.fields()
		f.answered("complete", req)
		return Completions{Req: req, Word: word, Items: fishCompletions(items)}
	}
	return nil
}
