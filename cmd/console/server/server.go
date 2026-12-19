// Package server is the console's server (console server): the process
// that runs sessions (see package session), here or on another machine. For
// now it runs one, over stdin and stdout, a JSON message per line, for as
// long as its shell runs and its stdin is open; the app (see package app)
// runs a server for each of a page's connections, and relays them.
//
// The server and the app share one binary but no code: the server never
// serves HTTP or loads the client, and the app never runs a shell. The
// isolation test in cmd/console keeps it so.
package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/internal/shell"
)

// Config says how to run shells.
type Config struct {
	// Dir is where shells start.
	Dir string
	// Shell is the shell to run: bash or fish, or a path to one; "" for
	// the user's, if it's fish, or else bash.
	Shell string
}

// Run runs a session over stdin and stdout, and exits once its shell
// does, or once stdin closes.
func Run(c Config) {
	if c.Shell == "" {
		c.Shell = defaultShell()
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	handleSignals()
	// Only messages go to stdout: anything else writing there would break
	// them.
	out := os.Stdout
	os.Stdout = os.Stderr
	conn := newLines(os.Stdin, out)
	helper := helperCommand()
	s, err := session.Start(shell.Options{Shell: c.Shell, Dir: c.Dir, Pager: helper, Browser: helper}, conn.Write)
	if err != nil {
		log.Printf("starting %s: %v", c.Shell, err)
		conn.Write(session.Update{Type: "error", Message: "could not start " + c.Shell})
		shutdown(1)
	}
	running.Store(s)
	serve(conn, s)
	shutdown(0)
}

// serve relays the client's requests on conn to s, until its shell exits
// or conn's input ends.
//
// TODO: sessions should outlive connections, so that reloading the page or
// opening a second window reattaches instead of starting a new shell: a
// per-user server would keep them, and route each connection's requests to
// the sessions it's attached to.
func serve(conn *lines, s *session.Session) {
	go func() {
		<-s.Done()
		conn.Close()
	}()
	for {
		var req session.Request
		if err := conn.Read(&req); err != nil {
			var syntaxErr *json.SyntaxError
			if errors.As(err, &syntaxErr) {
				conn.Write(session.Update{Type: "error", Message: "malformed request"})
				continue
			}
			return
		}
		s.Handle(req)
	}
}

// running is the session, once it's started, to close on the way out.
var running atomic.Pointer[session.Session]

// shutdown closes the session, so it doesn't outlive the process, and exits.
func shutdown(code int) {
	if s := running.Load(); s != nil {
		s.Close()
	}
	os.Exit(code)
}

// handleSignals makes SIGINT, SIGTERM and SIGHUP close the session before
// the process exits, so it doesn't outlive it, and keeps SIGPIPE from
// killing it first. A signal the process was started with ignored (SIGINT
// and SIGQUIT from a script's `&`, SIGHUP under nohup) stays ignored by
// it. Handled, not ignored, so that shells and their programs don't
// inherit it ignored: ignored signals stay ignored across exec, and every
// program would ignore ^C.
func handleSignals() {
	quit := make(chan os.Signal, 1)
	for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		if signal.Ignored(sig) {
			signal.Notify(make(chan os.Signal, 1), sig)
		} else if sig != syscall.SIGQUIT {
			signal.Notify(quit, sig)
		}
	}
	// A write to a closed stdout or stderr, as when an ssh connection drops,
	// is then an error (EPIPE), not death by SIGPIPE before shutdown: the
	// session sees stdin close and closes. Handled, not ignored,
	// for the same reason as above.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	go func() {
		sig := <-quit
		log.Printf("%v: closing the session", sig)
		shutdown(0)
	}()
}

// lines is a connection to the client over stdio: its messages, a line
// each, as JSON.
type lines struct {
	in   chan []byte // closed at the end of input
	mu   sync.Mutex
	out  io.Writer
	done chan struct{}
	once sync.Once
}

func newLines(r io.Reader, w io.Writer) *lines {
	l := &lines{in: make(chan []byte), out: w, done: make(chan struct{})}
	go func() {
		defer close(l.in)
		br := bufio.NewReader(r)
		for {
			line, err := br.ReadBytes('\n')
			if len(line) > 0 {
				select {
				case l.in <- line:
				case <-l.done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return l
}

// Read reads the client's next request. A *json.SyntaxError is for one
// that wasn't JSON; any other error ends the connection.
func (l *lines) Read(req *session.Request) error {
	select {
	case line, ok := <-l.in:
		if !ok {
			return io.EOF
		}
		return json.Unmarshal(line, req)
	case <-l.done:
		return errClosed
	}
}

// Write sends the client an update.
func (l *lines) Write(u session.Update) error {
	data, err := json.Marshal(u)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.out.Write(append(data, '\n'))
	return err
}

// Close ends the connection's input, once the session's shell has exited.
func (l *lines) Close() { l.once.Do(func() { close(l.done) }) }

var errClosed = errors.New("the session has ended")

// defaultShell is the user's shell if it's fish, which sessions can run as
// well as bash, and bash otherwise.
func defaultShell() string {
	if sh := os.Getenv("SHELL"); shell.IsFish(sh) {
		return sh
	}
	return "bash"
}

// helperCommand is this binary, which runs as the shell's pager and
// browser (by links), or "" to page with cat, and leave $BROWSER be, if
// it can't be found.
func helperCommand() string {
	exe, err := os.Executable()
	if err != nil {
		log.Println("paging with cat:", err)
		return ""
	}
	return exe
}
