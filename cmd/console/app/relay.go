// The relay: each page's WebSocket, relayed to a session of its own.

package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

// Version is the version of the session protocol (session.Version) that
// the client speaks.
const Version = 3

// A Command runs the console, with args, where sessions run.
type Command func(args ...string) *exec.Cmd

// A Relay relays a session to each page's WebSocket: a new one, or the one
// the page names, which it had before (reloaded, or reconnecting).
type Relay struct {
	// Console finds the console where sessions run, before the first.
	Console func() (*remote, error)
	// Args are new sessions' flags, for console server.
	Args []string
	// Origins are the pages, besides those the relay serves, that may
	// connect. The origin check only keeps other web pages out; the token
	// is what admits a page.
	Origins []string
	// Shown reports whether a window of the app's own shows a session.
	Shown func(session string) bool

	connecting sync.Mutex                 // held while connecting, and to read these
	console    *remote                    // nil at first
	host       *host                      // nil at first
	child      atomic.Pointer[os.Process] // the last run to connect
	mu         sync.Mutex
	next       *ahead // started ahead, for the next page
	running    map[*session]bool
	forwards   forwards
}

// A session starting ahead of a connection, or that couldn't.
type ahead struct {
	done chan struct{}
	s    *session
	err  error
}

// Start starts a session ahead, for the next connection: so that its shell
// starts as the window opens and the page loads. If it can't, the page is
// told why.
func (r *Relay) Start() {
	a := &ahead{done: make(chan struct{})}
	r.mu.Lock()
	r.next = a
	r.mu.Unlock()
	go func() {
		defer close(a.done)
		a.s, a.err = r.open(map[string]any{"type": "start"})
		if a.err != nil {
			log.Print(a.err)
		}
	}()
}

// ServeHTTP relays a session to a page's WebSocket, both ways, for as long
// as both last: the session it names (?session=), or a new one, in a
// directory and with a shell it names (?dir=, ?shell=) or else as Args say.
func (r *Relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	conn, err := websocket.Accept(w, req, &websocket.AcceptOptions{OriginPatterns: r.Origins})
	if err != nil {
		log.Println(err)
		return
	}
	defer conn.CloseNow()
	ctx := req.Context()
	sendError := func(err error) {
		log.Print(err)
		msg, _ := json.Marshal(map[string]string{"type": "error", "message": err.Error()})
		conn.Write(ctx, websocket.MessageText, msg)
	}

	var s *session
	switch q := req.URL.Query(); {
	case q.Get("session") != "":
		s, err = r.open(map[string]any{"type": "attach", "session": q.Get("session")})
	case q.Get("dir") != "" || q.Get("shell") != "":
		s, err = r.open(map[string]any{"type": "start", "dir": q.Get("dir"), "shell": q.Get("shell")})
	default:
		s, err = r.take()
	}
	if err != nil {
		sendError(err)
		conn.Close(websocket.StatusInternalError, "")
		return
	}
	// The session's messages, to the page, until it ends.
	go func() {
		defer conn.Close(websocket.StatusNormalClosure, "")
		for msg := s.first; ; {
			if err := checkVersion(msg); err != nil {
				sendError(err)
				break
			}
			if conn.Write(ctx, websocket.MessageText, msg) != nil {
				break
			}
			var err error
			if msg, err = readMessage(s.out); err != nil {
				break
			}
		}
		s.end()
	}()
	// The page's requests, to the session, a line each.
	for {
		_, msg, err := conn.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == websocket.StatusGoingAway || fromNative(req) && !r.Shown(s.id()) {
				// The page went (closed, reloaded): the session needn't
				// wait long for it. A window of the app's own may go
				// without saying so, but then it no longer shows the
				// session. If it does, the connection is lost, as when
				// the computer sleeps: Chromium closes them all, even
				// those on this machine. The page will be back for it.
				s.bye()
			}
			break
		}
		var line bytes.Buffer
		if json.Compact(&line, msg) != nil {
			continue
		}
		line.WriteByte('\n')
		if _, err := s.stream.Write(line.Bytes()); err != nil {
			break
		}
	}
	s.stream.Close()
}

// take is a session for a new connection: the one started ahead, once it
// has, or else a new one.
func (r *Relay) take() (*session, error) {
	r.mu.Lock()
	a := r.next
	r.next = nil
	r.mu.Unlock()
	if a == nil {
		return r.open(map[string]any{"type": "start"})
	}
	<-a.done
	return a.s, a.err
}

// A session is one on the host, on a stream of its connection, which relays
// it to one page.
type session struct {
	stream *yamux.Stream
	out    *bufio.Reader // the stream's
	first  []byte        // its first message, read by open
	ended  chan struct{} // closed once the host is done with it
}

// id is the session's, which its hello says.
func (s *session) id() string {
	var hello struct{ Session string }
	json.Unmarshal(s.first, &hello)
	return hello.Session
}

// bye tells the session the page went on purpose, and ends the relay.
func (s *session) bye() {
	io.WriteString(s.stream, `{"type":"bye"}`+"\n")
	s.stream.Close()
}

// end ends the relay, and waits for the host to have done so. Whoever reads
// the session's messages calls it, once.
func (s *session) end() {
	s.stream.Close()
	io.Copy(io.Discard, s.out)
	close(s.ended)
}

// Close says goodbye to every session relayed, as the app exits, waits a
// little for them to hear it, and closes the connection.
func (r *Relay) Close() {
	r.mu.Lock()
	var all []*session
	for s := range r.running {
		all = append(all, s)
	}
	if a := r.next; a != nil {
		r.next = nil
		go func() {
			if <-a.done; a.s != nil {
				a.s.bye()
				a.s.end()
			}
		}()
	}
	r.mu.Unlock()
	var wg sync.WaitGroup
	for _, s := range all {
		wg.Go(func() {
			s.bye()
			<-s.ended
		})
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	if r.connecting.TryLock() {
		defer r.connecting.Unlock()
		if r.host != nil {
			r.host.mux.Close()
		}
	} else if p := r.child.Load(); p != nil {
		// Still connecting: asked to end, as ssh may be asking for a
		// password, and is to leave the terminal as it was.
		if p.Signal(syscall.SIGTERM) != nil {
			p.Kill() // on Windows
		}
	}
}

// ask opens a stream on the host's connection, for what ask says. It connects
// first, if it must, and again if that turns out to have been lost.
func (r *Relay) ask(ask map[string]any) (*host, *session, error) {
	h, fresh, err := r.connection()
	if err != nil {
		return nil, nil, err
	}
	s, err := h.open(ask)
	if err != nil && !fresh {
		if h, _, err = r.connection(); err != nil {
			return nil, nil, err
		}
		s, err = h.open(ask)
	}
	return h, s, err
}

// open opens a session, as ask says: a new one, or one to attach to.
func (r *Relay) open(ask map[string]any) (*session, error) {
	began := time.Now()
	h, s, err := r.ask(ask)
	if err == nil {
		err = checkVersion(s.first)
	}
	if err != nil {
		if s != nil {
			s.bye()
			go s.end()
		}
		return nil, err
	}
	log.Printf("a session was ready in %v", time.Since(began).Round(time.Millisecond))
	r.mu.Lock()
	if r.running == nil {
		r.running = map[*session]bool{}
	}
	r.running[s] = true
	r.mu.Unlock()
	go func() {
		<-s.ended
		r.mu.Lock()
		delete(r.running, s)
		r.mu.Unlock()
		r.rest(h)
	}()
	return s, nil
}

// rest stops what goes on with no session, if there's none again for a while:
// ports forwarded, and the connection.
func (r *Relay) rest(h *host) {
	h.release()
	time.AfterFunc(hostLinger, func() {
		r.mu.Lock()
		idle := len(r.running) == 0
		r.mu.Unlock()
		if idle {
			r.forwards.stopAll() // which may have kept it
			h.release()
		}
	})
}

// connected is the connection to the host, if there's one; or once there is, if
// it's connecting.
func (r *Relay) connected() *host {
	r.connecting.Lock()
	defer r.connecting.Unlock()
	if r.host == nil || r.host.mux.IsClosed() {
		return nil
	}
	return r.host
}

// connection is the connection to the host, and whether it's new. The first may
// have to copy the console there, which can take a while: it's made with the
// window open, which says it's connecting. What fails is tried again for the
// next page.
func (r *Relay) connection() (h *host, fresh bool, err error) {
	r.connecting.Lock()
	defer r.connecting.Unlock()
	if r.host != nil && !r.host.mux.IsClosed() {
		return r.host, false, nil
	}
	if r.console == nil {
		if r.console, err = r.Console(); err != nil {
			return nil, false, err
		}
	}
	if h, err = connect(r.console, r.Args, r.child.Store); err != nil {
		return nil, false, err
	}
	r.host = h
	return h, true, nil
}

// readMessage reads the next message. Other lines are logged and skipped:
// over ssh, a host's startup files may say things before the console starts.
func readMessage(from *bufio.Reader) ([]byte, error) {
	for {
		line, err := from.ReadBytes('\n')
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
	if hello.Version != Version {
		return fmt.Errorf("The console there speaks version %d of its protocol, and this one %d: update the older", hello.Version, Version)
	}
	return nil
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
