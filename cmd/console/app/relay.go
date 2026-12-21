// The relay: each page's WebSocket, relayed to a session of its own.

package app

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Version is the version of the session protocol (session.Version) that
// the client speaks.
const Version = 3

// A Command runs the console, with args, where sessions run.
type Command func(args ...string) *exec.Cmd

// A Relay relays a session to each page's WebSocket: a new one, or the one
// the page names, which it had before (reloaded, or reconnecting).
type Relay struct {
	// Command is the command that runs the console where sessions run.
	Command Command
	// Args are a new session's flags, after console server.
	Args []string
	// Advice is what to do if the console it runs is too old.
	Advice string
	// Prepare, if Command isn't set, finds Command and Advice, before the
	// first session, and again until it works. Over ssh it asks the host
	// what it is, and may copy the console there, which can take a while:
	// so it's done with the window open, which says it's connecting.
	Prepare func() (command Command, advice string, err error)
	// Origins are the pages, besides those the relay serves, that may
	// connect. The origin check only keeps other web pages out; the token
	// is what admits a page.
	Origins []string

	preparing sync.Mutex // held while preparing, and to read Command and Advice
	mu        sync.Mutex
	next      *ahead // started ahead, for the next connection
	running   map[*session]bool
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
		a.s, a.err = r.startNew()
		if a.err != nil {
			log.Print(a.err)
		}
	}()
}

// ServeHTTP relays a session to a page's WebSocket, both ways, for as long
// as both last: the session it names (?session=), or a new one, in a
// directory it names (?dir=) or else as Args say.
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
		s, err = r.start("-attach", q.Get("session"))
	case q.Get("dir") != "":
		s, err = r.startNew("-dir=" + q.Get("dir")) // the last -dir counts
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
			if msg, err = s.message(); err != nil {
				break
			}
		}
		s.in.Close()
		<-s.exited
	}()
	// The page's requests, to the session, a line each.
	for {
		_, msg, err := conn.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == websocket.StatusGoingAway || fromNative(req) {
				// The page went (closed, reloaded): the session needn't
				// wait long for it. A window of the app's own may go
				// without saying so; and its connection, on this
				// machine, isn't lost any other way. (A browser's may
				// be: from another machine, or by a tab put to sleep.)
				s.bye()
			}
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

// take is a session for a new connection: the one started ahead, once it
// has, or else a new one.
func (r *Relay) take() (*session, error) {
	r.mu.Lock()
	a := r.next
	r.next = nil
	r.mu.Unlock()
	if a == nil {
		return r.startNew()
	}
	<-a.done
	return a.s, a.err
}

// command is the command that runs a session, and what to do if the
// console it runs is too old: prepared, the first time it works.
func (r *Relay) command() (Command, string, error) {
	r.preparing.Lock()
	defer r.preparing.Unlock()
	if r.Command == nil {
		command, advice, err := r.Prepare()
		if err != nil {
			return nil, "", err
		}
		r.Command, r.Advice = command, advice
	}
	return r.Command, r.Advice, nil
}

// A session is a child, console server, that relays a session to one page.
type session struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	first  []byte        // its first message, read by start
	exited chan struct{} // closed once it has
}

// bye tells the session the page went on purpose, and ends the relay.
func (s *session) bye() {
	io.WriteString(s.in, `{"type":"bye"}`+"\n")
	s.in.Close()
}

// Close says goodbye to every session relayed, as the app exits, and
// waits a little for them to hear it.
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
			}
		}()
	}
	r.mu.Unlock()
	var wg sync.WaitGroup
	for _, s := range all {
		wg.Go(func() {
			s.bye()
			<-s.exited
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
}

// startNew starts a new session, with Args and these flags.
func (r *Relay) startNew(flags ...string) (*session, error) {
	return r.start(slices.Concat(r.Args, flags)...)
}

// start runs a server with flags, which starts a session or attaches to
// one, and reads its first message: or, if it ends before it says anything,
// what went wrong.
func (r *Relay) start(flags ...string) (*session, error) {
	command, advice, err := r.command()
	if err != nil {
		return nil, err
	}
	cmd := command(append([]string{"server"}, flags...)...)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	// What it says goes to the log, and the last of it explains a failure.
	var said tail
	cmd.Stderr = io.MultiWriter(log.Writer(), &said)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &session{cmd: cmd, in: in, out: bufio.NewReader(out), exited: make(chan struct{})}
	first, err := s.message()
	if err == nil {
		err = checkVersion(first)
	}
	if err != nil {
		in.Close()
		cmd.Wait()
		if advice != "" && strings.Contains(said.String(), "unknown command") {
			return nil, fmt.Errorf("The console there is older than this one: it can't run a session for it (console server). %s", advice)
		}
		if err != io.EOF {
			return nil, err
		}
		return nil, fmt.Errorf("the console didn't start%s", said.String())
	}
	s.first = first
	r.mu.Lock()
	if r.running == nil {
		r.running = map[*session]bool{}
	}
	r.running[s] = true
	r.mu.Unlock()
	go func() {
		cmd.Wait()
		close(s.exited)
		r.mu.Lock()
		delete(r.running, s)
		r.mu.Unlock()
	}()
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

// NewToken returns a random per-launch secret. Any web page can send
// requests to localhost, so what a page asks for requires this token, as
// well as the Origin check that websocket.Accept does by default.
func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Guard admits requests that have the token (?token=) and name a loopback
// host, which defeats DNS rebinding (where Origin and Host both name the
// attacker). It lets the page of a window of the app's own, which is from
// another origin, read the answers.
func Guard(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		switch strings.Trim(host, "[]") {
		case "localhost", "127.0.0.1", "::1":
		default:
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		got := r.URL.Query().Get("token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		if fromNative(r) {
			w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
		}
		next.ServeHTTP(w, r)
	})
}

// Client serves the client's files, to be checked for changes each time:
// with -web_dir, they change as they're edited.
func Client(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	})
}
