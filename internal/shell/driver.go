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
// asked for what Shell needs of it (commands run) and answers. Most of that is in the shell's own
// language (server.bash). What every shell shares, the terminal and the commands
// run in it, is Shell's, as are the responses all give (readControl).
type driver interface {
	// launch is the shell's process, to start. Requests may come once it has.
	launch(l launch) (*exec.Cmd, error)
	// run asks the shell to run command id. s.mu is held.
	run(id int, command string) error
}

// launch is what a shell starts with: the program at path, serving over the
// channel, with env and files in dir.
type launch struct {
	channel
	path  string
	env   []string
	dir   string
	nonce string // in the markers of a command's output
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

// writeFile writes a file for the shell, name, and returns its path.
func (l launch) writeFile(name, text string) (string, error) {
	path := filepath.Join(l.dir, name)
	return path, os.WriteFile(path, []byte(text), 0o600)
}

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
