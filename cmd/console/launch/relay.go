package launch

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/raggedy/console/internal/loopback"
)

// sessionVersion is the version of the session protocol (server.Version)
// that the client built into the launcher speaks.
const sessionVersion = 1

// nativeOrigin is where a window of the launcher's own (nativeWindow) has
// its page from, in-process. Pages from there may connect, as well as the
// launcher's own: the origin check only keeps other web pages out, and the
// token is what admits a page.
const nativeOrigin = "wails.localhost"

// How long the launcher waits for a browser's window to connect; after the
// last window closes, for another (a reload) before it exits; and after it
// loses the last without a goodbye, as the computer sleeps, for it to
// reconnect.
const (
	windowFirst = time.Minute
	windowAfter = 3 * time.Second
	windowLost  = 12 * time.Hour
)

// A launcher serves its window's page, and relays a session to each
// connection the page makes, as the server itself would: a session run as
// a child of the launcher's, so on whichever machine the launcher reaches.
type launcher struct {
	command    func() *exec.Cmd // runs a session
	advice     string           // what to do if its console is too old
	windowFile string

	mu   sync.Mutex
	next *session // started ahead, for the first connection

	windows windows
}

func (l *launcher) handler(client fs.FS, token string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", loopback.Client(client))
	mux.Handle("/ws", loopback.Guard(token, http.HandlerFunc(l.relay)))
	// A browser's window, as it goes (closed, reloaded): see windows.goodbye.
	mux.Handle("POST /bye", loopback.Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.windows.goodbye()
		w.WriteHeader(http.StatusNoContent)
	})))
	// A browser's window, as it moves: where to open the next.
	mux.Handle("POST /window", loopback.Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b Bounds
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&b); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := saveWindow(l.windowFile, b); err != nil {
			log.Println("keeping the window's place:", err)
		}
		w.WriteHeader(http.StatusNoContent)
	})))
	return mux
}

// relay relays a session to a page's WebSocket, both ways, for as long as
// both last.
func (l *launcher) relay(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{nativeOrigin}})
	if err != nil {
		log.Println(err)
		return
	}
	defer conn.CloseNow()
	l.windows.add()
	defer l.windows.remove()
	ctx := r.Context()

	s, err := l.take()
	if err != nil {
		log.Print(err)
		msg, _ := json.Marshal(map[string]string{"type": "error", "message": err.Error()})
		conn.Write(ctx, websocket.MessageText, msg)
		conn.Close(websocket.StatusInternalError, "")
		return
	}
	// The session's messages, to the page, until it ends.
	go func() {
		defer conn.Close(websocket.StatusNormalClosure, "")
		closed := false
		for msg := s.first; ; {
			if err := checkVersion(msg); err != nil {
				log.Print(err)
				msg, _ = json.Marshal(map[string]string{"type": "error", "message": err.Error()})
				conn.Write(ctx, websocket.MessageText, msg)
				break
			}
			closed = closed || bytes.HasPrefix(msg, []byte(`{"type":"closed"`))
			if conn.Write(ctx, websocket.MessageText, msg) != nil {
				break
			}
			var err error
			if msg, err = s.message(); err != nil {
				break
			}
		}
		s.in.Close()
		s.cmd.Wait()
		if closed {
			l.windows.goodbye() // its shell exited: nothing to come back to
		}
	}()
	// The page's requests, to the session, a line each.
	for {
		_, msg, err := conn.Read(ctx)
		if err != nil {
			break
		}
		var line bytes.Buffer
		if json.Compact(&line, msg) != nil {
			continue
		}
		line.WriteByte('\n')
		if _, err := s.in.Write(line.Bytes()); err != nil {
			break
		}
	}
	s.in.Close() // and the session exits
}

// take is a session for a new connection: the one started ahead, or else
// a new one.
func (l *launcher) take() (*session, error) {
	l.mu.Lock()
	s := l.next
	l.next = nil
	l.mu.Unlock()
	if s != nil {
		return s, nil
	}
	return l.start()
}

// A session is a child, console -stdio, that runs a shell for one window.
type session struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	out   *bufio.Reader
	first []byte // its first message, read by start
}

// start starts a session, and reads its first message: or, if it ends
// before it says anything, what went wrong.
func (l *launcher) start() (*session, error) {
	cmd := l.command()
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	// What it says goes to the log, and the last of it explains a failure.
	var said tail
	cmd.Stderr = io.MultiWriter(logs, &said)
	quiet(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &session{cmd: cmd, in: in, out: bufio.NewReader(out)}
	first, err := s.message()
	if err == nil {
		err = checkVersion(first)
	}
	if err != nil {
		in.Close()
		cmd.Wait()
		if l.advice != "" && strings.Contains(said.String(), "-stdio") {
			return nil, fmt.Errorf("The console there is older than this launcher: it can't run a session for it (console -stdio). %s", l.advice)
		}
		if err != io.EOF {
			return nil, err
		}
		return nil, fmt.Errorf("the console didn't start%s", said.String())
	}
	s.first = first
	return s, nil
}

// message is the session's next message. Other lines are logged and
// skipped: over ssh, a host's startup files may say things before the
// console starts.
func (s *session) message() ([]byte, error) {
	for {
		line, err := s.out.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			if line[0] == '{' {
				return line, nil
			}
			log.Printf("not a message: %s", line)
		}
		if err != nil {
			return nil, err
		}
	}
}

// checkVersion checks that a session's hello says it speaks the client's
// version of their protocol.
func checkVersion(msg []byte) error {
	if !bytes.HasPrefix(msg, []byte(`{"type":"hello"`)) {
		return nil
	}
	var hello struct{ Version int }
	json.Unmarshal(msg, &hello)
	if hello.Version != sessionVersion {
		return fmt.Errorf("The console there speaks version %d of its protocol, and this window %d: update the older", hello.Version, sessionVersion)
	}
	return nil
}

// windows counts a browser's windows, by their connections, to exit once
// none is open: see watch.
type windows struct {
	mu    sync.Mutex
	open  int
	idle  chan struct{} // closed once idle; nil until watch
	after time.Duration // after a goodbye
	lost  time.Duration // after a connection lost without one
	timer *time.Timer
	byeAt time.Time // the last goodbye
}

// A goodbye explains a connection that closes within this of it.
const byeFresh = 10 * time.Second

// watch returns a channel closed if no window connects within first, or once
// none has been connected for after, after a goodbye, or for lost, after a
// connection closed without one: lost, as the computer slept, and to come
// back.
func (o *windows) watch(first, after, lost time.Duration) <-chan struct{} {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.idle, o.after, o.lost = make(chan struct{}), after, lost
	if o.open == 0 {
		o.startIdle(first)
	}
	return o.idle
}

func (o *windows) add() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.open++
	if o.timer != nil {
		o.timer.Stop()
	}
}

func (o *windows) remove() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.open--
	if o.idle != nil && o.open == 0 {
		if time.Since(o.byeAt) < byeFresh {
			o.startIdle(o.after)
		} else {
			o.startIdle(o.lost)
		}
	}
}

// goodbye records that a window went on purpose (closed, reloaded), or its
// shell exited: the connection that closes with it wasn't lost, so not
// waited for. It may come just before that or just after.
func (o *windows) goodbye() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.byeAt = time.Now()
	if o.idle != nil && o.open == 0 {
		o.startIdle(o.after)
	}
}

// startIdle closes o.idle after d, if no window is open then. o.mu is held.
func (o *windows) startIdle(d time.Duration) {
	if o.timer != nil {
		o.timer.Stop()
	}
	o.timer = time.AfterFunc(d, func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.open == 0 {
			select {
			case <-o.idle:
			default:
				close(o.idle)
			}
		}
	})
}

// tail keeps the last few lines written to it.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

// String is the lines kept, after a colon, or "".
func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := strings.TrimSpace(string(t.buf))
	if s == "" {
		return ""
	}
	return ":\n\n" + s
}
