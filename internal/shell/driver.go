package shell

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// driver is how a kind of shell is made to serve: how it starts, and how it's
// asked for what Shell needs of it (commands run, history,
// completions, suggestions) and answers. Most of that is in the shell's own
// language (server.bash, server.zsh, server.fish, server.sh); the shells of Oils have a
// protocol for it (oils.go). What every shell shares, the terminal and the
// commands run in it, is Shell's, as are the responses all give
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
	// arguments (see Shell.request). s.mu is held.
	send(fields ...string) error
	// complete asks for completions of the last word of before, answered
	// by a Completions event with req.
	complete(req int, before string) error
	// suggest asks what to suggest for line, answered by a Suggestion event
	// with req.
	suggest(req int, line string) error
	// control reads and handles a response of the shell's own, of kind. It
	// returns the event that is, or nil.
	control(kind string, in *responses) Event
	// exitCode is what the shell said it exits with, if that's not its
	// status. s.mu is held.
	exitCode() (int, bool)
	// quiet: what the shell writes to the terminal between commands is no
	// output, and isn't shown.
	quiet() bool
	// modeOf is how the running command reads its input, by what was seen of
	// its terminal.
	modeOf(Mode) Mode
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

// channel is the shell's ends of how it serves, the same for each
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
// the paths in its environment (see pipePaths).
func (d baseDriver) givePipes(cmd *exec.Cmd, l launch) error {
	requests, responses, err := d.s.pipePaths(cmd, l)
	cmd.Env = append(cmd.Env, "RAGGEDY_REQUESTS="+requests, "RAGGEDY_RESPONSES="+responses)
	return err
}

// writeFile writes a file for the shell, name, and returns its path.
func (l launch) writeFile(name, text string) (string, error) {
	path := filepath.Join(l.dir, name)
	return path, os.WriteFile(path, []byte(text), 0o600)
}

// Kinds are the shells there's a driver for, but for sh, which every system has
// and is only for those with none of these.
var Kinds = []string{"bash", "zsh", "fish", "osh", "ysh", "pwsh"}

// Kind is which of Kinds a shell's path or name (Options.Shell) is, or sh, or
// "" for one that isn't known. Its name may go on, as fish-3.7's.
func Kind(shell string) string {
	switch filepath.Base(shell) {
	case "sh", "ash", "dash":
		return "sh"
	case "powershell": // 5.1's
		return "pwsh"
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
func newDriver(kind string, s *Shell) driver {
	base := baseDriver{s}
	lines := lineDriver{base, ansiCQuote, map[int]word{}}
	switch kind {
	case "zsh":
		return &zshDriver{lines}
	case "fish":
		return &fishDriver{baseDriver: base}
	case "osh", "ysh":
		return &oilsDriver{baseDriver: base, kind: kind}
	case "pwsh":
		return &powershellDriver{base}
	case "sh":
		lines.quote = shellWord
		return &shDriver{lineDriver: lines}
	}
	return &bashDriver{lines}
}

// baseDriver is what a driver does, unless its shell differs.
type baseDriver struct{ s *Shell }

func (d baseDriver) ready() { d.s.saveModes() }

func (baseDriver) started() {}

func (d baseDriver) interrupt() error { return signalForeground(d.s.ptyFd, unix.SIGINT) }

// suggest answers none: only fish and PowerShell suggest.
func (d baseDriver) suggest(req int, _ string) error {
	go d.s.emit(Suggestion{Req: req})
	return nil
}

func (baseDriver) control(string, *responses) Event { return nil }

func (baseDriver) exitCode() (int, bool) { return 0, false }

func (baseDriver) quiet() bool { return false }

func (baseDriver) modeOf(m Mode) Mode { return m }

func (baseDriver) jobControl() bool { return true }

// writeFields writes fields to a pipe, each ended by a NUL, as responses reads
// them.
func writeFields(pipe *os.File, fields ...string) error {
	_, err := pipe.WriteString(strings.Join(fields, "\x00") + "\x00")
	return err
}

// maxItems bounds the completions and the history entries given, and expected
// of a shell.
const maxItems = 1000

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

// fields reads a count, then that many fields.
func (in *responses) fields() []string {
	n := in.number()
	out := make([]string, 0, min(n, maxItems))
	for range n {
		if out = append(out, in.field()); in.err != nil {
			return nil
		}
	}
	return out
}
