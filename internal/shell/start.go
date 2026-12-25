package shell

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/raggedy/console/internal/browse"
	"github.com/raggedy/console/internal/pager"
	"github.com/raggedy/console/internal/readline"
	"github.com/raggedy/console/internal/termios"
)

// Options say how to start a session.
type Options struct {
	// Shell is the path to a shell, or its name on $PATH: which it is goes
	// by its name (see Kind). The default is bash.
	Shell string
	Dir   string   // starting directory
	Env   []string // environment; defaults to os.Environ()
	Cols  uint16
	Rows  uint16
	// Pager is the path of a program that runs pager.Main when it's run by
	// the name pager.Name (pager.Invoked). $PAGER, $GIT_PAGER and $JJ_PAGER
	// (jj ignores $PAGER) are a link to it by that name (or a copy: see
	// linkOrCopy), a plain path, so `cmd | $PAGER` works in fish too, which
	// doesn't split variables into words. Paged output then comes as
	// Output with Stream "pager", read as far as PagerMore asks; reading no
	// further holds up the program writing it. Without it, $PAGER is cat.
	Pager string
	// Browser is the path of a program that runs browse.Main when it's run
	// by the name browse.Name. $BROWSER is a link to it by that name, and
	// pages it's asked to open come as Browse events.
	Browser string
	// Vars names variables whose values in the shell (where commands set
	// them, as a venv's activate does) come as Vars events, when they
	// change. Names of letters, digits and _.
	Vars []string
}

// StartTimeout is how long a shell may take to start before it's Stuck.
var StartTimeout = 10 * time.Second

// Start launches the shell. Read events from Events until a Closed event.
func Start(opts Options) (*Session, error) {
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
	s := &Session{
		events:  make(chan Event, 64),
		pending: make(map[int]*pending),
		pagerOn: opts.Pager != "",
		vars:    opts.Vars,
		openKey: rand.Text(),
		answers: make(chan string, 16),
		colors:  Colors{Fg: "#1b1b1b", Bg: "#ffffff"}, // till the client says
		pagers:  make(map[int]*pager.Stream),
		rows:    int(opts.Rows),
		stop:    make(chan struct{}),
		wake:    make(chan struct{}, 1),
		stirred: make(chan struct{}, 1),
	}
	s.watcher.s = s
	s.driver = newDriver(Kind(opts.Shell), s)
	if err := s.startShell(opts, nonce); err != nil {
		s.closeFiles()
		os.RemoveAll(s.tmp)
		return nil, err
	}

	s.readers.Add(2)
	go s.readOutput(nonce)
	go s.readControl()
	go s.answerQueries()
	go s.poll()
	go s.wait()
	go s.watchStart()
	return s, nil
}

// startShell starts the shell's process, on a pty and pipes of its own.
func (s *Session) startShell(opts Options, nonce string) error {
	var err error
	if s.tmp, err = tempDir(); err != nil {
		return err
	}
	// For what's run as another user (su) to run the pager by its name. The
	// other files are only this one's to read.
	if err := os.Chmod(s.tmp, 0o711); err != nil {
		return err
	}
	env, err := s.environment(opts)
	if err != nil {
		return err
	}
	ch, err := s.openChannel(opts)
	if err != nil {
		return err
	}
	cmd, err := s.driver.launch(launch{
		channel: ch,
		path:    opts.Shell,
		env:     env,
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
	s.shell = cmd
	return err
}

// tempDir makes a folder for a session's files, among them its pager and
// browser: in the temporary folder, or if programs can't be run from there, as
// some systems have it (mounted noexec), in the user's cache folder.
func tempDir() (string, error) {
	parents := []string{os.TempDir()}
	if cache, err := os.UserCacheDir(); err == nil {
		parents = append(parents, filepath.Join(cache, "raggedy-console"))
	}
	for _, in := range parents {
		os.MkdirAll(in, 0o700)
		dir, err := os.MkdirTemp(in, "console-")
		if err != nil {
			continue
		}
		probe := filepath.Join(dir, "probe")
		os.WriteFile(probe, nil, 0o700)
		runs := unix.Access(probe, unix.X_OK) == nil
		os.Remove(probe)
		if runs {
			return dir, nil
		}
		os.Remove(dir)
	}
	return os.MkdirTemp("", "console-") // with a pager that can't be run
}

// openChannel opens the session's pty and pipes, and returns the shell's
// ends. For why stderr is a pipe, see notes/stderr.md.
func (s *Session) openChannel(opts Options) (channel, error) {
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

// environment is the shell's environment. It writes the files it names into
// s.tmp: an inputrc, which programs using readline load, so completion can
// talk to them, and links to the pager and the browser.
func (s *Session) environment(opts Options) ([]string, error) {
	inputrc := filepath.Join(s.tmp, "inputrc")
	if err := os.WriteFile(inputrc, []byte(readline.Inputrc(opts.Env)), 0o600); err != nil {
		return nil, err
	}
	// Startup files do things for the terminal the server was started from,
	// by its name: macOS's zshrc keeps a history for each of Terminal's.
	env := withoutVars(opts.Env,
		"TERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERM_SESSION_ID", "COLORTERM",
		"PAGER", "GIT_PAGER", "JJ_PAGER", "MANPAGER", "PROMPT_COMMAND", "INPUTRC", browse.KeyVar)
	// Not TERM=dumb, which turns off color in most programs.
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor", "INPUTRC="+inputrc)
	// dialog leaves the alternate screen to draw on the main one, unless told
	// to keep to it.
	if _, set := lookupEnv(env, "DIALOGOPTS"); !set {
		env = append(env, "DIALOGOPTS=--keep-tite")
	}

	pagerCommand := "cat" // others would take over the screen
	if opts.Pager != "" {
		link := filepath.Join(s.tmp, pager.Name)
		if err := linkOrCopy(opts.Pager, link); err != nil {
			return nil, err
		}
		pagerCommand = shellWord(link)
	}
	env = append(env, "PAGER="+pagerCommand, "GIT_PAGER="+pagerCommand, "JJ_PAGER="+pagerCommand)

	if opts.Browser != "" {
		link := filepath.Join(s.tmp, browse.Name)
		if err := linkOrCopy(opts.Browser, link); err != nil {
			return nil, err
		}
		env = append(withoutVars(env, "BROWSER"), "BROWSER="+link, browse.KeyVar+"="+s.openKey)
	}
	return env, nil
}

// watchStart says the shell is Stuck if it isn't ready in time.
func (s *Session) watchStart() {
	select {
	case <-time.After(StartTimeout):
	case <-s.stop:
		return
	}
	s.mu.Lock()
	stuck := !s.ready && !s.closed
	early := string(s.early)
	s.mu.Unlock()
	if stuck {
		s.emit(Stuck{Wrote: early})
	}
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

// shellWord quotes a path for sh, if it must be: unquoted, `cmd | $PAGER`
// works too, as shells don't remove quotes from a variable they expand.
func shellWord(path string) string {
	if plainWord.MatchString(path) {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// plainWord matches a word sh reads as itself, needing no quotes.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// linkOrCopy makes a hard link to a program, or else (on another file
// system) a copy. Not a symbolic link: man, under Ubuntu's AppArmor profile,
// can't run a program kept on NFS, as a home directory may be, even by a link
// from elsewhere, though it can run a copy.
func linkOrCopy(program, path string) error {
	if os.Link(program, path) == nil {
		return nil
	}
	in, err := os.Open(program)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
