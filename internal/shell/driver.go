package shell

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// driver is how a kind of shell serves a session: how it starts, and how it's
// asked for what the session needs of it (commands run, history,
// completions, suggestions) and answers. Most of that is in the shell's own
// language (server.bash, server.zsh, server.fish, server.sh); the shells of Oils have a
// protocol for it (oils.go). What every shell shares, the terminal and the
// commands run in it, is the Session's, as are the responses all give
// (readControl).
//
// baseDriver has what most do alike, and lineDriver more, for bash, zsh and sh.
type driver interface {
	// launch is the shell's process, to start. Requests may come once it has.
	launch(l launch) (*exec.Cmd, error)
	// ready: the shell's startup files have run, and the terminal's modes
	// are those each command starts with.
	ready()
	// run asks the shell to run command id. s.mu is held.
	run(id int, command string) error
	// started: the shell has started the command.
	started()
	// interrupt sends ^C to the running command, whose terminal has signals
	// on.
	interrupt() error
	// send sends a request that isn't a command: its kind, then its
	// arguments (see Session.request). s.mu is held.
	send(fields ...string) error
	// complete asks for completions of the last word of before, answered
	// by a Completions event with req.
	complete(req int, before string) error
	// suggest asks what to suggest for line, answered by a Suggestion event
	// with req.
	suggest(req int, line string) error
	// control handles a response of the shell's own, of kind.
	control(kind string, in *responses)
	// exitCode is what the shell said it exits with, if that's not its
	// status. s.mu is held.
	exitCode() (int, bool)
	// quiet: what the shell writes to the terminal between commands is no
	// output, and isn't shown.
	quiet() bool
	// jobControl: commands run in process groups of their own.
	jobControl() bool
}

// launch is what a shell starts with: the program at path, serving over the
// channel, with env and files in dir.
type launch struct {
	channel
	path  string
	env   []string
	dir   string
	nonce string   // in the markers of a command's output
	vars  []string // Options.Vars
}

// channel is the shell's ends of how it serves a session, the same for each
// shell: the terminal its commands run in, pipes for requests to it and
// its responses, and one for its commands' stderr.
type channel struct {
	tty, requests, responses, stderr *os.File
}

func (c channel) close() {
	for _, f := range []*os.File{c.tty, c.requests, c.responses, c.stderr} {
		f.Close()
	}
}

// serverEnv is env, with what a server in the shell's language needs to know.
func (l launch) serverEnv() []string {
	return append(l.env, "RAGGEDY_VARS="+strings.Join(l.vars, " "))
}

// givePipes has cmd, a shell, find its pipes for requests and responses by
// the paths in its environment. On Linux they're this process's, so what the
// shell runs, some as another user or in a sandbox, doesn't inherit them.
// Elsewhere it does, as fds 3 for responses and 4 for requests, but for what
// the shell closes them for; so that it can, on Linux they're /dev/null.
func (d baseDriver) givePipes(cmd *exec.Cmd, l launch) error {
	requests, responses := "/dev/fd/4", "/dev/fd/3"
	cmd.ExtraFiles = []*os.File{l.responses, l.requests}
	if runtime.GOOS == "linux" {
		null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		cmd.ExtraFiles = []*os.File{null, null}
		// Kept open here, as the shell may only have them open while it uses
		// them.
		for _, p := range []struct {
			pipe *os.File
			path *string
		}{{l.requests, &requests}, {l.responses, &responses}} {
			kept, err := dupFile(p.pipe)
			if err != nil {
				return err
			}
			d.s.kept = append(d.s.kept, kept)
			*p.path = fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), kept.Fd())
		}
	}
	cmd.Env = append(cmd.Env, "RAGGEDY_REQUESTS="+requests, "RAGGEDY_RESPONSES="+responses)
	return nil
}

func dupFile(f *os.File) (*os.File, error) {
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), f.Name()), nil
}

// writeFile writes a file for the shell, name, and returns its path.
func (l launch) writeFile(name, text string) (string, error) {
	path := filepath.Join(l.dir, name)
	return path, os.WriteFile(path, []byte(text), 0o600)
}

// Kinds are the shells there's a driver for, but for sh, which every system has
// and is only for those with none of these.
var Kinds = []string{"bash", "zsh", "fish", "osh", "ysh"}

// Kind is which of Kinds a shell's path or name (Options.Shell) is, or sh, or
// "" for one that isn't known. Its name may go on, as fish-3.7's.
func Kind(shell string) string {
	switch filepath.Base(shell) {
	case "sh", "ash", "dash":
		return "sh"
	}
	for _, kind := range Kinds {
		if strings.HasPrefix(filepath.Base(shell), kind) {
			return kind
		}
	}
	return ""
}

// newDriver is the driver for a shell, by its Kind: bash's, for one that
// isn't known.
func newDriver(kind string, s *Session) driver {
	base := baseDriver{s}
	switch kind {
	case "zsh":
		return &zshDriver{newLineDriver(base)}
	case "fish":
		return &fishDriver{baseDriver: base}
	case "osh", "ysh":
		return &oilsDriver{baseDriver: base, kind: kind}
	case "sh":
		return &shDriver{lineDriver: newLineDriver(base)}
	}
	return &bashDriver{newLineDriver(base)}
}

// baseDriver is what a driver does, unless its shell differs.
type baseDriver struct{ s *Session }

func (d baseDriver) ready() { d.s.saveModes() }

func (baseDriver) started() {}

func (d baseDriver) interrupt() error { return signalForeground(d.s.ptyFd, unix.SIGINT) }

// suggest answers none: only fish suggests.
func (d baseDriver) suggest(req int, _ string) error {
	go d.s.emit(Event{Kind: Suggestion, Req: req})
	return nil
}

func (baseDriver) control(string, *responses) {}

func (baseDriver) exitCode() (int, bool) { return 0, false }

func (baseDriver) quiet() bool { return false }

func (baseDriver) jobControl() bool { return true }

// responses reads what the shell answers: NUL-terminated fields. After an
// error, err, they're empty.
type responses struct {
	r   *bufio.Reader
	err error
}

func (in *responses) field() string {
	if in.err != nil {
		return ""
	}
	var f string
	f, in.err = in.r.ReadString(0)
	return strings.TrimSuffix(f, "\x00")
}

func (in *responses) number() int {
	n, _ := strconv.Atoi(in.field())
	return n
}

// take reads n fields.
func (in *responses) take(n int) []string {
	out := make([]string, 0, min(n, maxItems))
	for range n {
		if out = append(out, in.field()); in.err != nil {
			return nil
		}
	}
	return out
}

// fields reads a count, then that many fields.
func (in *responses) fields() []string { return in.take(in.number()) }
