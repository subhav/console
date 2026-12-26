package shell

import (
	_ "embed"
	"os/exec"
	"slices"
	"strconv"
	"time"
)

//go:embed server.fish
var fishScript string

// fishDriver is fish: it reads requests in a loop (see
// server.fish). Guarded by Shell.mu.
type fishDriver struct {
	baseDriver
	runAt      time.Time // when the running command was sent
	exitStatus *int      // the status fish 3 exits with, if it said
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

// run asks fish to run a command. f.s.mu is held.
func (f *fishDriver) run(id int, command string) error {
	f.runAt = time.Now()
	return f.send("run", strconv.Itoa(id), command)
}

// complete isn't done yet: it has none.
func (f *fishDriver) complete(req int, _ string) error {
	go f.s.emit(Completions{Req: req})
	return nil
}

// control handles fish's own responses: as its server loads, from its
// line editor, and its answers.
func (f *fishDriver) control(kind string, in *responses) Event {
	s := f.s
	switch kind {
	case "modes": // as its server loads: answered once saved
		s.saveModes()
		s.mu.Lock()
		f.send("")
		s.mu.Unlock()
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
	}
	return nil
}
