// Package session runs a shell session for the console's web client, on
// stdin and stdout (console session), a JSON message per line: for as long
// as its shell runs, and its stdin is open. Whatever runs a command, here
// or on another machine, can run one; the app (see package app) relays one
// to each of a page's connections.
package session

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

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

// config is the session's, set once by Run.
var config Config

// Run runs a session over stdin and stdout, and exits once its shell
// does, or once stdin closes.
func Run(c Config) {
	if c.Shell == "" {
		c.Shell = defaultShell()
	}
	config = c
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	handleSignals()
	// Only messages go to stdout: anything else writing there would break
	// them.
	out := os.Stdout
	os.Stdout = os.Stderr
	serveSession(newLines(os.Stdin, out))
	shutdown(0)
}

// running is the session, once it's started, to close on the way out.
var running atomic.Pointer[shell.Session]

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

// lines carries a session's messages, a line each, as JSON.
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

// Read reads the next request. A *json.SyntaxError is for one that wasn't
// JSON; any other error ends the session.
func (l *lines) Read(req *Request) error {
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

func (l *lines) Write(u Update) error {
	data, err := json.Marshal(u)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.out.Write(append(data, '\n'))
	return err
}

// Close ends the session, once its shell has exited.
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

// serveSession runs a shell session over t, until the shell exits or t's
// input ends.
//
// TODO: sessions should outlive connections, so that reloading the page or
// opening a second window reattaches instead of starting a new shell: a
// per-user server would keep them, which this would connect to.
func serveSession(t *lines) {
	sess, err := shell.Start(shell.Options{Shell: config.Shell, Dir: config.Dir, Pager: pagerCommand()})
	if err != nil {
		log.Printf("starting %s: %v", config.Shell, err)
		t.Write(Update{Type: "error", Message: "could not start " + config.Shell})
		return
	}
	running.Store(sess)
	defer sess.Close()
	send := t.Write

	// Forward session events. Keep draining after errors so the session
	// can always deliver its final Closed event.
	go func() {
		ok := true
		for e := range sess.Events() {
			if ok {
				ok = send(toUpdate(e)) == nil
			}
			if e.Kind == shell.Closed {
				log.Printf("the shell exited (%d)", e.Code)
				t.Close()
				return
			}
		}
	}()

	for {
		var req Request
		if err := t.Read(&req); err != nil {
			var syntaxErr *json.SyntaxError
			if errors.As(err, &syntaxErr) {
				send(Update{Type: "error", Message: "malformed request"})
				continue
			}
			return
		}
		switch req.Type {
		case "run":
			if err := sess.Run(req.ID, req.Command); err != nil {
				send(Update{Type: "error", ID: ptr(req.ID), Message: err.Error()})
			}
		case "input":
			// Input that arrives just after its command ended is dropped.
			if err := sess.Input(req.ID, req.Data); err != nil && err != shell.ErrNotRunning {
				send(Update{Type: "error", Message: err.Error()})
			}
		case "interrupt":
			sess.Interrupt(req.ID)
		case "stop":
			sess.Stop(req.ID)
		case "history":
			if req.In != 0 {
				if err := sess.ProgramHistory(req.In); err != nil && err != shell.ErrNotRunning {
					send(Update{Type: "error", Message: "history: " + err.Error()})
				}
				break
			}
			if err := sess.History(); err != nil {
				send(Update{Type: "error", Message: "history: " + err.Error()})
			}
		case "complete":
			// Always answer, so the client isn't left waiting.
			if err := sess.Complete(req.ID, req.In, req.Command); err != nil {
				send(Update{Type: "completions", ID: ptr(req.ID), Items: []shell.Completion{}})
			}
		case "suggest":
			if err := sess.Suggest(req.ID, req.Command); err != nil {
				send(Update{Type: "suggestion", ID: ptr(req.ID)})
			}
		case "eof":
			if err := sess.EOF(); err != nil {
				send(Update{Type: "error", Message: "eof: " + err.Error()})
			}
		case "dir":
			// Answered, moved or not, unless a command runs.
			if err := sess.Move(req.Action == "prev"); err != nil && err != shell.ErrBusy {
				send(Update{Type: "error", Message: "dir: " + err.Error()})
			}
		case "pager":
			switch req.Action {
			case "more":
				sess.PagerMore(req.ID, req.Lines)
			case "search":
				sess.PagerSearch(req.ID, req.Query)
			case "close":
				sess.PagerClose(req.ID)
			default:
				send(Update{Type: "error", Message: "unknown pager action " + strconv.Quote(req.Action)})
			}
		case "open":
			// In the background: the application may take a while to start.
			go func() {
				if err := openFile(req.URI); err != nil {
					send(Update{Type: "error", Message: err.Error()})
				}
			}()
		case "resize":
			if err := sess.Resize(req.Cols, req.Rows); err != nil {
				send(Update{Type: "error", Message: err.Error()})
			}
		default:
			send(Update{Type: "error", Message: "unknown request type " + strconv.Quote(req.Type)})
		}
	}
}

func toUpdate(e shell.Event) Update {
	switch e.Kind {
	case shell.Ready:
		return Update{Type: "hello", Version: Version, Shell: filepath.Base(config.Shell), Dir: e.Dir}
	case shell.Output:
		return Update{Type: "output", ID: ptr(e.ID), Stream: e.Stream, Data: e.Data}
	case shell.Exit:
		return Update{Type: "exit", ID: ptr(e.ID), Code: ptr(e.Code), Dir: e.Dir}
	case shell.Mode:
		return Update{Type: "mode", ID: ptr(e.ID), Echo: ptr(e.Echo), Canonical: ptr(e.Canonical), LineEditor: ptr(e.LineEditor)}
	case shell.Screen:
		return Update{Type: "screen", ID: ptr(e.ID), Alternate: ptr(e.Alternate)}
	case shell.Job:
		return Update{Type: "job", ID: ptr(e.ID), Pgid: ptr(e.Pgid), Name: e.Name}
	case shell.History:
		u := Update{Type: "history", Entries: e.Entries}
		if e.ID != 0 {
			u.ID = ptr(e.ID)
		}
		return u
	case shell.Completions:
		return Update{Type: "completions", ID: ptr(e.ID), Word: e.Word, Items: e.Items}
	case shell.Suggestion:
		return Update{Type: "suggestion", ID: ptr(e.ID), Data: e.Data}
	case shell.Pager:
		return Update{Type: "pager", ID: ptr(e.ID), State: e.State, Lines: ptr(e.Lines)}
	case shell.Dir:
		return Update{Type: "dir", Dir: e.Dir}
	case shell.Closed:
		return Update{Type: "closed", Code: ptr(e.Code)}
	case shell.Stuck:
		msg := stuckMessage(filepath.Base(config.Shell), e.Data)
		log.Print(msg)
		return Update{Type: "error", Message: msg}
	}
	return Update{Type: "error", Message: fmt.Sprintf("unknown event %d", e.Kind)}
}

// pagerCommand is the shell command that runs this binary as a pager, or ""
// to page with cat if the binary can't be found.
func pagerCommand() string {
	exe, err := os.Executable()
	if err != nil {
		log.Println("paging with cat:", err)
		return ""
	}
	return exe
}

// escapes matches terminal escape sequences, as fish writes around its prompt.
var escapes = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)|[ -/]*[0-~])`)

// stuckMessage says a shell hasn't started, with the last lines it wrote to
// its terminal, which may say why.
func stuckMessage(name, early string) string {
	msg := fmt.Sprintf("%s hasn't started after %s", name, shell.StartTimeout)
	text := strings.ReplaceAll(escapes.ReplaceAllString(early, ""), "\r", "")
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	if len(lines) == 0 {
		return msg + ", and has written nothing. Something in its startup files may be waiting."
	}
	return msg + ". It last wrote: " + strings.Join(lines, " / ")
}
