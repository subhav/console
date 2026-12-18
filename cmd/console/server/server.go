// Package server runs shells for the console's web client: a session for
// each connection, which runs a shell (see internal/shell) for as long as
// the connection lasts. It serves the client, and a session over a
// WebSocket for each page (Run); or one session over its stdin and stdout
// (Stdio), for a launcher to relay to its window (see package launch).
package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/raggedy/console/internal/loopback"
	"github.com/raggedy/console/internal/shell"
)

// Config says what to serve, where, and how.
type Config struct {
	// Addr is where to listen, host:port: for Run.
	Addr string
	// Client is the web client's files: for Run.
	Client fs.FS
	// Dir is where shells start.
	Dir string
	// Shell is the shell to run: bash or fish, or a path to one; "" for
	// the user's, if it's fish, or else bash.
	Shell string
}

// config is the server's, set once by Run or Stdio.
var config Config

func setup(c Config) {
	if c.Shell == "" {
		c.Shell = defaultShell()
	}
	config = c
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	handleSignals()
}

// Run serves the client, and a session for each of its pages, until the
// server exits, which it does from here.
func Run(c Config) {
	setup(c)
	token := loopback.NewToken()
	mux := http.NewServeMux()
	mux.Handle("/", loopback.Client(c.Client))
	mux.Handle("/ws", loopback.Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			log.Println(err)
			return
		}
		defer conn.CloseNow()
		serveSession(r.Context(), webSocket{conn})
	})))
	ln, err := net.Listen("tcp", c.Addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Open http://%s/#token=%s", ln.Addr(), token)
	log.Print(http.Serve(ln, mux))
	shutdown(1)
}

// Stdio runs one session over stdin and stdout, a message per line, and
// exits once its shell does, or once stdin closes. A launcher runs it, here
// or on another machine (over ssh, or in WSL), to relay to its window.
func Stdio(c Config) {
	setup(c)
	// Only messages go to stdout: anything else writing there would break
	// them.
	out := os.Stdout
	os.Stdout = os.Stderr
	serveSession(context.Background(), newLines(os.Stdin, out))
	shutdown(0)
}

// shutdown closes every session, so they don't outlive the server, and exits.
func shutdown(code int) {
	sessions.closeAll()
	os.Exit(code)
}

// handleSignals makes SIGINT, SIGTERM and SIGHUP close every session
// before the server exits, so they don't outlive it, and keeps SIGPIPE from
// killing it first. A signal the server
// was started with ignored (SIGINT and SIGQUIT from a script's `&`, SIGHUP
// under nohup) stays ignored by the server. Handled, not ignored, so that
// shells and their programs don't inherit it ignored: ignored signals stay
// ignored across exec, and every program would ignore ^C.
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
	// server sees stdin close and closes its sessions. Handled, not ignored,
	// for the same reason as above.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	go func() {
		sig := <-quit
		log.Printf("%v: closing sessions", sig)
		shutdown(0)
	}()
}

// sessions are the open sessions, to close when the server stops.
var sessions = openSessions{m: map[*shell.Session]bool{}}

type openSessions struct {
	mu sync.Mutex
	m  map[*shell.Session]bool
}

func (o *openSessions) add(s *shell.Session) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.m[s] = true
}

func (o *openSessions) remove(s *shell.Session) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.m, s)
}

func (o *openSessions) closeAll() {
	o.mu.Lock()
	defer o.mu.Unlock()
	var wg sync.WaitGroup
	for s := range o.m {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Close()
		}()
	}
	wg.Wait()
}

// A transport carries a session's messages: a WebSocket, or lines of stdio.
type transport interface {
	// Read reads the next request. A *json.SyntaxError is for one that
	// wasn't JSON; any other error ends the session.
	Read(ctx context.Context, req *Request) error
	Write(ctx context.Context, u Update) error
	// Close ends the session, once its shell has exited.
	Close()
}

type webSocket struct{ conn *websocket.Conn }

func (w webSocket) Read(ctx context.Context, req *Request) error {
	return wsjson.Read(ctx, w.conn, req)
}

func (w webSocket) Write(ctx context.Context, u Update) error {
	return wsjson.Write(ctx, w.conn, u)
}

func (w webSocket) Close() { w.conn.Close(websocket.StatusNormalClosure, "shell exited") }

// lines is a transport of a message per line, as JSON.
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

func (l *lines) Read(ctx context.Context, req *Request) error {
	select {
	case line, ok := <-l.in:
		if !ok {
			return io.EOF
		}
		return json.Unmarshal(line, req)
	case <-l.done:
		return net.ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *lines) Write(ctx context.Context, u Update) error {
	data, err := json.Marshal(u)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.out.Write(append(data, '\n'))
	return err
}

func (l *lines) Close() { l.once.Do(func() { close(l.done) }) }

// defaultShell is the user's shell if it's fish, which sessions can run as
// well as bash, and bash otherwise.
func defaultShell() string {
	if sh := os.Getenv("SHELL"); shell.IsFish(sh) {
		return sh
	}
	return "bash"
}

// serveSession runs one shell session for the life of a connection.
//
// TODO: sessions should outlive connections, so that reloading the page or
// opening a second window reattaches instead of starting a new shell.
func serveSession(ctx context.Context, t transport) {
	sess, err := shell.Start(shell.Options{Shell: config.Shell, Dir: config.Dir, Pager: pagerCommand()})
	if err != nil {
		log.Printf("starting %s: %v", config.Shell, err)
		t.Write(ctx, Update{Type: "error", Message: "could not start " + config.Shell})
		return
	}
	sessions.add(sess)
	defer func() {
		sess.Close()
		sessions.remove(sess)
	}()

	send := func(u Update) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return t.Write(ctx, u)
	}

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
		if err := t.Read(ctx, &req); err != nil {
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
