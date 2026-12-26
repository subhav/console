package shell

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// driver is how a kind of shell is made to serve: how it starts, and how it's
// asked for what Shell needs of it (commands run, history,
// completions) and answers. Most of that is in the shell's own language
// (server.bash). What every shell shares, the terminal and the
// commands run in it, is Shell's, as are the responses all give (readControl).
type driver interface {
	// launch is the shell's process, to start. Requests may come once it has.
	launch(l launch) (*exec.Cmd, error)
	// run asks the shell to run command id. s.mu is held.
	run(id int, command string) error
	// send sends a request that isn't a command: its kind, then its
	// arguments (see Shell.request). s.mu is held.
	send(fields ...string) error
	// complete asks for completions of the last word of before, answered
	// by a Completions event with req.
	complete(req int, before string) error
	// control reads and handles a response of the shell's own, of kind. It
	// returns the event that is, or nil.
	control(kind string, in *responses) Event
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

// writeFile writes a file for the shell, name, and returns its path.
func (l launch) writeFile(name, text string) (string, error) {
	path := filepath.Join(l.dir, name)
	return path, os.WriteFile(path, []byte(text), 0o600)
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
