// Package server runs shells for the console's web client: it serves the
// client, and a session over a WebSocket for each window, which runs a
// shell (see internal/shell) for as long as the window is connected.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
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

	"github.com/raggedy/console/cmd/console/launch"
	"github.com/raggedy/console/internal/shell"
)

// How long a launcher's server (-serve) waits for its window to connect;
// after the last window closes, for another (a reload) before it exits; and
// after it loses the last without a goodbye, as the computer sleeps, for it
// to reconnect.
const (
	appFirstWindow = time.Minute
	appLastWindow  = 3 * time.Second
	appLostWindow  = 12 * time.Hour
)

// Config says what to serve, where, and how.
type Config struct {
	// Addr is where to listen: host:port, or unix:/path for a socket.
	Addr string
	// Client is the web client's files.
	Client fs.FS
	// Dir is where shells start.
	Dir string
	// Shell is the shell to run: bash or fish, or a path to one; "" for
	// the user's, if it's fish, or else bash.
	Shell string
	// Launched is for a launcher's server (console -serve): it says how to
	// reach it on stdout, and exits when no window is open or stdin closes.
	Launched bool
}

// config is the server's, set once by Run.
var config Config

// Run serves until the server exits, which it does from here.
func Run(c Config) {
	if c.Shell == "" {
		c.Shell = defaultShell()
	}
	config = c
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	handleSignals()
	client := c.Client

	token := newToken()
	mux := http.NewServeMux()
	mux.Handle("/", noCache(http.FileServerFS(client)))
	mux.Handle("/ws", requireLocalHost(sessionHandler(token)))
	mux.Handle("POST /bye", requireLocalHost(byeHandler(token)))

	ln, err := listen(c.Addr)
	if err != nil {
		log.Fatal(err)
	}
	if c.Launched {
		// Its launcher tunnels to it, and opens the window.
		report(launch.Handshake{Console: launch.ProtocolVersion, Addr: ln.Addr().String(), Token: token})
		sessions.whenIdle(appFirstWindow, appLastWindow, appLostWindow, func() {
			log.Print("no window open: exiting")
			shutdown(0)
		})
		go func() {
			io.Copy(io.Discard, os.Stdin)
			log.Print("launcher gone: exiting")
			shutdown(0)
		}()
	} else {
		log.Printf("Open http://%s/#token=%s", ln.Addr(), token)
	}
	log.Print(http.Serve(ln, mux))
	shutdown(1)
}

// listen listens on host:port, or on a Unix socket for unix:/path, which
// only this user can connect to: a socket's permissions are the check.
func listen(where string) (net.Listener, error) {
	path, ok := strings.CutPrefix(where, "unix:")
	if !ok {
		return net.Listen("tcp", where)
	}
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	ln, err := net.Listen("unix", path)
	if err == nil {
		socket = path
	}
	return ln, err
}

// socket is the Unix socket listened on, if any, to remove on the way out.
var socket string

// shutdown closes every session, so they don't outlive the server, and exits.
func shutdown(code int) {
	sessions.closeAll()
	if socket != "" {
		os.Remove(socket)
	}
	os.Exit(code)
}

// reportMu keeps lines to the launcher whole.
var reportMu sync.Mutex

// report tells the launcher something, as a line of JSON on stdout.
func report(v any) {
	data, _ := json.Marshal(v)
	reportMu.Lock()
	defer reportMu.Unlock()
	os.Stdout.Write(append(data, '\n'))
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
	// With whenIdle: what to do, and when, once no session is open.
	idle      func()
	idleAfter time.Duration // after a goodbye
	idleLost  time.Duration // after a connection lost without one
	idleTimer *time.Timer
	byeAt     time.Time // the last goodbye
}

// A goodbye explains a connection that closes within this of it.
const byeFresh = 10 * time.Second

func (o *openSessions) add(s *shell.Session) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.m[s] = true
	if o.idleTimer != nil {
		o.idleTimer.Stop()
	}
}

func (o *openSessions) remove(s *shell.Session) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.m, s)
	if o.idle != nil && len(o.m) == 0 {
		if time.Since(o.byeAt) < byeFresh {
			o.startIdle(o.idleAfter)
		} else {
			o.startIdle(o.idleLost)
		}
	}
}

// goodbye records that a window went on purpose (closed, reloaded), or its
// shell exited: the connection that closes with it wasn't lost, so not
// waited for. It may come just before that or just after.
func (o *openSessions) goodbye() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.byeAt = time.Now()
	if o.idle != nil && len(o.m) == 0 {
		o.startIdle(o.idleAfter)
	}
}

// whenIdle calls idle if no session opens within first, or once none has
// been open for after, after a goodbye, or for lost, after a connection
// closed without one: lost, as the computer slept, and to come back.
func (o *openSessions) whenIdle(first, after, lost time.Duration, idle func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.idle, o.idleAfter, o.idleLost = idle, after, lost
	if len(o.m) == 0 {
		o.startIdle(first)
	}
}

// startIdle calls o.idle after d, if no session is open then. o.mu is held.
func (o *openSessions) startIdle(d time.Duration) {
	if o.idleTimer != nil {
		o.idleTimer.Stop()
	}
	o.idleTimer = time.AfterFunc(d, func() {
		o.mu.Lock()
		empty := len(o.m) == 0
		o.mu.Unlock()
		if empty {
			o.idle()
		}
	})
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

// newToken returns a random per-launch secret. Any web page can send requests
// to localhost, so the WebSocket requires this token in addition to the
// Origin check that websocket.Accept does by default.
func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// requireLocalHost rejects requests whose Host header isn't a loopback name,
// which defeats DNS rebinding (where Origin and Host both name the attacker).
func requireLocalHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		switch strings.Trim(host, "[]") {
		case "localhost", "127.0.0.1", "::1":
			next.ServeHTTP(w, r)
		default:
			http.Error(w, "forbidden host", http.StatusForbidden)
		}
	})
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

// byeHandler takes a page's goodbye as it goes: see openSessions.goodbye.
func byeHandler(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.URL.Query().Get("token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		sessions.goodbye()
		w.WriteHeader(http.StatusNoContent)
	})
}

// windowOrigins are the pages, besides the server's own, that may connect:
// the page of console.exe's window (launch.nativeWindow), the client built
// into it, which Wails serves from this origin in-process. The origin
// check only keeps other web pages out; the token is what admits a page.
var windowOrigins = []string{"wails.localhost"}

func sessionHandler(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.URL.Query().Get("token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: windowOrigins})
		if err != nil {
			log.Println(err)
			return
		}
		defer conn.CloseNow()
		serveSession(r.Context(), conn)
	})
}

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
func serveSession(ctx context.Context, conn *websocket.Conn) {
	sess, err := shell.Start(shell.Options{Shell: config.Shell, Dir: config.Dir, Pager: pagerCommand()})
	if err != nil {
		log.Printf("starting %s: %v", config.Shell, err)
		conn.Close(websocket.StatusInternalError, "could not start "+config.Shell)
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
		return wsjson.Write(ctx, conn, u)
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
				sessions.goodbye() // nothing to come back to
				conn.Close(websocket.StatusNormalClosure, "shell exited")
				return
			}
		}
	}()

	for {
		var req Request
		if err := wsjson.Read(ctx, conn, &req); err != nil {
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
		case "window":
			// Kept by the launcher, where the window is.
			if config.Launched && req.Window != nil {
				report(launch.WindowReport{Window: *req.Window})
			}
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
		return Update{Type: "hello", Shell: filepath.Base(config.Shell), Dir: e.Dir}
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
