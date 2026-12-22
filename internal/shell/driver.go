package shell

import (
	"bufio"
	"os/exec"
	"strconv"
	"strings"
)

// driver drives the command server a shell runs for a session, in its own
// language (server.bash, server.zsh, server.fish): how the shell starts, and how it's
// asked for what the session needs of it (commands run, history,
// completions, suggestions) and answers. A headless shell protocol would
// make that one way, for any shell, and this its Go side. What every shell
// shares, the terminal and the commands run in it, is the Session's.
type driver interface {
	// launch is the shell at path, its process to start, serving over ch
	// with env; its files go in dir.
	launch(path string, ch channel, env []string, dir string) (*exec.Cmd, error)
	// ready: the shell's startup files have run, and the terminal's modes
	// are those each command starts with.
	ready()
	// run asks the shell to run command id. s.mu is held.
	run(id int, command string) error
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
	control(kind string, in *responses) error
	// exitCode is what the shell said it exits with, if that's not its
	// status. s.mu is held.
	exitCode() (int, bool)
}

// responses reads what the shell answers: NUL-terminated fields.
type responses struct{ r *bufio.Reader }

func (in *responses) field() (string, error) {
	f, err := in.r.ReadString(0)
	return strings.TrimSuffix(f, "\x00"), err
}

// fields reads a count, then that many fields.
func (in *responses) fields() ([]string, error) {
	n, err := in.field()
	if err != nil {
		return nil, err
	}
	count, _ := strconv.Atoi(n)
	out := make([]string, 0, min(count, 1000))
	for range count {
		f, err := in.field()
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}
