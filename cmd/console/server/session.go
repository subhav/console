package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/internal/shell"
)

// How long a session waits, with no client attached, before it ends: for
// its first; after a client went on purpose (its window closed, or
// reloaded, to attach again); and after one was lost (as the computer
// slept, or ssh dropped), to come back.
const (
	firstWait = time.Minute
	byeWait   = time.Minute
	lostWait  = 24 * time.Hour
)

// runSession runs session id, started by startSession: its shell, and a
// socket that clients attach to, one at a time. It says "ready" on file 3
// once they can, or why it can't. It exits once the shell does.
func runSession(id string, c Config) {
	// Most of its memory is output it keeps, which has no pointers for the
	// collector to follow: it may as well run often, and have less garbage.
	debug.SetGCPercent(25)
	if c.Shell == "" {
		c.Shell = defaultShell()
	}
	ready := os.NewFile(3, "ready")
	fail := func(msg string, err error) {
		log.Printf("%s: %v", msg, err)
		fmt.Fprintf(ready, "%s: %v\n", msg, err)
		os.Exit(1)
	}
	dir, err := socketDir()
	if err != nil {
		fail("no folder for the session's socket", err)
	}
	path := socketPath(dir, id)
	ln, err := net.Listen("unix", path)
	if err != nil {
		fail("the session can't listen", err)
	}
	helper := helperCommand()
	s, err := session.Start(id, shell.Options{Shell: c.Shell, Dir: existing(c.Dir), Pager: helper, Browser: helper})
	if err != nil {
		os.Remove(path)
		fail("could not start "+c.Shell, err)
	}
	d := newSessionServer(s, ln)
	d.log = logPath(dir, id)
	handleSignals(d.end)
	fmt.Fprintln(ready, "ready")
	ready.Close()
	go d.accept()
	<-s.Done()
	d.end()
}

// existing is dir, or if it's gone, as a new window's may be (the one it
// came from was in it), the nearest folder above it that isn't.
func existing(dir string) string {
	if dir == "~" || strings.HasPrefix(dir, "~/") { // as typed
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, dir[1:])
		}
	}
	for dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return dir
}

// A sessionServer serves a session's socket.
type sessionServer struct {
	s     *session.Session
	ln    net.Listener
	first time.Duration
	bye   time.Duration
	lost  time.Duration
	exit  func() // but in tests, os.Exit(0)
	log   string // the session's log, removed at its end

	mu       sync.Mutex
	attached *client // nil while none is
	closing  bool    // the last said goodbye, or there's been none
	dropped  bool    // the last was lost
	since    time.Time
	timer    *time.Timer
}

// A client is a connection attached to the session.
type client struct {
	conn net.Conn
	l    *lines
	bye  bool // it said it's going on purpose
	left bool // it said to leave the session running
}

func (c *client) close() {
	c.l.Close()
	c.conn.Close()
}

func newSessionServer(s *session.Session, ln net.Listener) *sessionServer {
	d := &sessionServer{s: s, ln: ln, first: firstWait, bye: byeWait, lost: lostWait, exit: func() { os.Exit(0) }, closing: true, since: time.Now()}
	d.wait(d.first)
	return d
}

// wait ends the session after d, unless a client attaches. d.mu is held,
// or the server is new.
func (d *sessionServer) wait(after time.Duration) {
	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.AfterFunc(after, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.attached == nil {
			log.Printf("no client for %v: ending the session", after)
			d.s.Close()
		}
	})
}

func (d *sessionServer) accept() {
	for {
		conn, err := d.ln.Accept()
		if err != nil {
			return
		}
		go d.serve(conn)
	}
}

// Info is a session's, as console sessions lists it.
type Info struct {
	session.Info
	PID      int   `json:"pid"`
	Attached bool  `json:"attached"`
	Closing  bool  `json:"closing,omitempty"` // it ends soon, unless a client comes: it's new, or its window closed, or is reloading
	Lost     bool  `json:"lost,omitempty"`    // its connection was, and may come back
	Since    int64 `json:"since,omitempty"`   // when the last client went, in ms since the epoch
}

// serve serves a connection, whose first message says what it's for (see
// message).
func (d *sessionServer) serve(conn net.Conn) {
	l := newLines(conn)
	first, err := l.Read()
	if err != nil {
		conn.Close()
		return
	}
	switch messageType(first) {
	case "attach":
		d.attach(&client{conn: conn, l: l})
	case "info":
		d.mu.Lock()
		i := Info{Info: d.s.Info(), PID: os.Getpid(), Attached: d.attached != nil, Closing: d.attached == nil && d.closing, Lost: d.attached == nil && d.dropped}
		if d.attached == nil {
			i.Since = d.since.UnixMilli()
		}
		d.mu.Unlock()
		data, _ := json.Marshal(i)
		conn.Write(append(data, '\n'))
		conn.Close()
	case "kill":
		log.Print("killed")
		d.s.Close() // and the process exits, which closes conn: it's gone
	default:
		conn.Close()
	}
}

// attach makes c the client, in place of any other, and relays its
// requests to the session until it goes.
func (d *sessionServer) attach(c *client) {
	d.mu.Lock()
	if old := d.attached; old != nil {
		old.l.Write(session.Gone{Message: "The session was opened in another window."})
		old.close()
	}
	d.attached = c
	d.timer.Stop()
	d.s.Attach(c.l.Write)
	d.mu.Unlock()
	for {
		line, err := c.l.Read()
		if err != nil {
			break
		}
		switch messageType(line) {
		case "bye":
			c.bye = true
			continue
		case "detach":
			c.left = true
		}
		if c.left {
			break
		}
		req, err := session.DecodeRequest(line)
		var syntaxErr *json.SyntaxError
		switch {
		case errors.As(err, &syntaxErr):
			c.l.Write(session.Error{Message: "malformed request"})
		case err != nil:
			c.l.Write(session.Error{Message: err.Error()})
		default:
			d.s.Handle(req)
		}
	}
	d.mu.Lock()
	if d.attached == c {
		d.attached = nil
		d.s.Detach()
		d.since = time.Now()
		d.closing, d.dropped = false, false
		switch {
		case c.left:
			// For as long as it takes.
		case c.bye:
			d.closing = true
			d.wait(d.bye)
		default:
			log.Print("the client was lost")
			d.dropped = true
			d.wait(d.lost)
		}
	}
	d.mu.Unlock()
	if c.left { // now that it's listed as detached
		c.l.Write(session.Gone{Message: "Detached: the session is still running."})
	}
	c.close()
}

// end ends the session, closing its shell, its client and its socket, and
// exits.
func (d *sessionServer) end() {
	d.s.Close()
	d.mu.Lock()
	if c := d.attached; c != nil {
		c.close()
	}
	d.mu.Unlock()
	d.ln.Close() // and removes the socket
	if d.log != "" {
		os.Remove(d.log)
	}
	d.exit()
}

// handleSignals makes SIGINT, SIGTERM and SIGHUP call end, so the shell
// doesn't outlive the session, and keeps SIGPIPE from killing it first. A
// signal the process was started with ignored stays ignored by it. Handled,
// not ignored, so that shells and their programs don't inherit it ignored:
// ignored signals stay ignored across exec, and every program would ignore
// ^C.
func handleSignals(end func()) {
	quit := make(chan os.Signal, 1)
	for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		if signal.Ignored(sig) {
			signal.Notify(make(chan os.Signal, 1), sig)
		} else if sig != syscall.SIGQUIT {
			signal.Notify(quit, sig)
		}
	}
	// A write to a client gone is then an error (EPIPE), not death by
	// SIGPIPE. Handled, not ignored, for the same reason as above.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	go func() {
		sig := <-quit
		log.Printf("%v: ending the session", sig)
		end()
	}()
}
