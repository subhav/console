package server

import (
	"encoding/json"
	"errors"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/cmd/console/session/protocol"
)

// How long a session waits, with no client attached, before it ends: for
// its first; and after a client went on purpose (its window closed, or
// reloaded, to attach again). After one that detached, or was lost (as the
// computer slept, or ssh dropped), it stays till it's ended.
const (
	firstWait = time.Minute
	byeWait   = time.Minute
)

// A sessionServer serves a session's socket.
type sessionServer struct {
	s       *session.Session
	ln      net.Listener
	bye     time.Duration // byeWait, but in tests
	exit    func()        // but in tests, os.Exit(0)
	log     string        // the session's log, removed at its end
	mu      sync.Mutex
	clients int // attached
	timer   *time.Timer
}

func newSessionServer(s *session.Session, ln net.Listener) *sessionServer {
	d := &sessionServer{s: s, ln: ln, bye: byeWait, exit: func() { os.Exit(0) }}
	d.wait(firstWait)
	return d
}

// wait ends the session after a time, unless a client attaches. d.mu is held,
// or the server is new.
func (d *sessionServer) wait(after time.Duration) {
	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.AfterFunc(after, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.clients == 0 {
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

// serve serves a connection, whose first message says what it's for (see
// message).
func (d *sessionServer) serve(conn net.Conn) {
	l := newLineConn(conn)
	first, err := l.Read()
	if err != nil {
		conn.Close()
		return
	}
	switch messageType(first) {
	case "attach":
		d.attach(l)
	default:
		conn.Close()
	}
}

// attach makes a connection one of the session's clients, and relays its
// requests to the session until it goes.
func (d *sessionServer) attach(l *lineConn) {
	d.mu.Lock()
	d.clients++
	d.timer.Stop()
	d.mu.Unlock()
	d.s.Join(l)
	bye, left := false, false // it said it's going on purpose; or to leave the session running
	for !left {
		line, err := l.Read()
		if err != nil {
			break
		}
		switch messageType(line) {
		case "bye":
			bye = true
			continue
		case "detach":
			left = true
			continue
		}
		req, err := protocol.DecodeRequest(line)
		var syntaxErr *json.SyntaxError
		switch {
		case errors.As(err, &syntaxErr):
			l.Write(protocol.Error{Message: "malformed request"})
		case err != nil:
			l.Write(protocol.Error{Message: err.Error()})
		default:
			d.s.Handle(l, req)
		}
	}
	d.s.Leave(l)
	d.mu.Lock()
	if d.clients--; d.clients == 0 {
		if bye && !left {
			d.wait(d.bye)
		}
	}
	d.mu.Unlock()
	if left {
		l.Write(protocol.Gone{Message: "Detached: the session is still running."})
	}
	l.conn.Close()
}

// end ends the session, closing its shell and its socket, and exits, which
// closes its clients' connections.
func (d *sessionServer) end() {
	d.s.Close()
	d.ln.Close() // and removes the socket
	if d.log != "" {
		os.Remove(d.log)
	}
	d.exit()
}
