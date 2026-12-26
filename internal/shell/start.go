package shell

import (
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"

	"github.com/creack/pty"

	"github.com/raggedy/console/internal/termios"
)

// Options say how to start a shell.
type Options struct {
	// Shell is the path to bash, or its name on $PATH, the default.
	Shell string
	Dir   string   // starting directory
	Env   []string // environment; defaults to os.Environ()
	Cols  uint16
	Rows  uint16
	// Vars names variables whose values in the shell (where commands set
	// them, as a venv's activate does) come as Vars events, when they
	// change. Names of letters, digits and _.
	Vars []string
}

// Start launches the shell. Read events from Events until a Closed event.
func Start(opts Options) (*Shell, error) {
	if opts.Shell == "" {
		opts.Shell = "bash"
	}
	if opts.Env == nil {
		opts.Env = os.Environ()
	}
	if opts.Cols == 0 {
		opts.Cols = 80
	}
	if opts.Rows == 0 {
		opts.Rows = 24
	}

	nonce := rand.Text()
	s := &Shell{
		events:  make(chan Event, 64),
		pending: make(map[int]*pending),
		vars:    opts.Vars,
		stop:    make(chan struct{}),
		wake:    make(chan struct{}, 1),
		stirred: make(chan struct{}, 1),
	}
	s.watcher.s = s
	s.driver = &bashDriver{lineDriver{s, map[int]word{}}}
	if err := s.startShell(opts, nonce); err != nil {
		s.closeFiles()
		os.RemoveAll(s.tmp)
		return nil, err
	}

	s.readers.Add(2)
	go s.readOutput(nonce)
	go s.readControl()
	go s.poll()
	go s.wait()
	return s, nil
}

// startShell starts the shell's process, on a pty and pipes of its own.
func (s *Shell) startShell(opts Options, nonce string) error {
	var err error
	if s.tmp, err = os.MkdirTemp("", "console-"); err != nil {
		return err
	}
	ch, err := s.openChannel(opts)
	if err != nil {
		return err
	}
	cmd, err := s.driver.launch(launch{
		channel: ch,
		path:    opts.Shell,
		env:     s.environment(opts),
		dir:     s.tmp,
		nonce:   nonce,
		vars:    opts.Vars,
	})
	if err != nil {
		ch.close()
		return err
	}
	cmd.Dir = opts.Dir
	// A new session with the pty (fd 1) as its controlling terminal, so the
	// shell does job control on it.
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}
	}
	err = cmd.Start()
	// The shell has its ends now.
	ch.close()
	if stdin, ok := cmd.Stdin.(*os.File); ok {
		stdin.Close()
	}
	for _, f := range cmd.ExtraFiles {
		f.Close()
	}
	s.cmd = cmd
	return err
}

// openChannel opens the pty and pipes, and returns the shell's
// ends. For why stderr is a pipe, see notes/stderr.md.
func (s *Shell) openChannel(opts Options) (channel, error) {
	var ch channel
	var errs [4]error
	s.ptmx, ch.tty, errs[0] = pty.Open()
	ch.requests, s.req, errs[1] = os.Pipe()
	s.respR, ch.responses, errs[2] = os.Pipe()
	s.errR, ch.stderr, errs[3] = os.Pipe()
	err := errors.Join(errs[:]...)
	if err == nil {
		s.ptyFd, s.ttyName = int(s.ptmx.Fd()), ch.tty.Name()
		err = errors.Join(
			pty.Setsize(s.ptmx, &pty.Winsize{Cols: opts.Cols, Rows: opts.Rows}),
			termios.External(s.ptyFd),
		)
	}
	if err != nil {
		ch.close()
	}
	return ch, err
}

// environment is the shell's environment.
func (s *Shell) environment(opts Options) []string {
	// Startup files do things for the terminal the server was started from,
	// by its name: macOS's zshrc keeps a history for each of Terminal's.
	env := withoutVars(opts.Env,
		"TERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERM_SESSION_ID", "COLORTERM",
		"PAGER", "GIT_PAGER", "JJ_PAGER", "MANPAGER", "PROMPT_COMMAND")
	// Not TERM=dumb, which turns off color in most programs.
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
	// dialog leaves the alternate screen to draw on the main one, unless told
	// to keep to it.
	if _, set := lookupEnv(env, "DIALOGOPTS"); !set {
		env = append(env, "DIALOGOPTS=--keep-tite")
	}

	// Other pagers would take over the screen.
	return append(env, "PAGER=cat", "GIT_PAGER=cat", "JJ_PAGER=cat")
}

// lookupEnv is the value of a variable in env, as os.LookupEnv is.
func lookupEnv(env []string, name string) (value string, set bool) {
	for _, kv := range slices.Backward(env) { // the last counts
		if value, set = strings.CutPrefix(kv, name+"="); set {
			return value, true
		}
	}
	return "", false
}

// withoutVars is env without the variables names.
func withoutVars(env []string, names ...string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(names, name)
	})
}
