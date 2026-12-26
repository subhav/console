// Package session is a session: a shell, run for the console's web clients,
// and what each of their requests does to it. A client and the
// session speak the session protocol (package protocol, mirrored in
// web/src/protocol.d.ts); the server (see package server) carries it.
package session

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

// A Session is a shell, run for its clients (see attach.go): it does what
// their requests say, and sends them updates. How they reach each other is
// the server's (see package server).
type Session struct {
	shell *shell.Shell
	name  string        // the shell's, as hello says
	done  chan struct{} // closed once the shell has exited

	// mu guards what follows, and orders the updates sent.
	mu         sync.Mutex
	commands   []*command
	shellCells int // how many of the shell's own output, but the last command's
	clients    map[Client]bool
	cols       uint16 // the terminal's
	rows       uint16
	timer      *time.Timer
	delay      time.Duration // until changes are sent
}

// Start starts a session's shell. Its updates go to clients once
// they join.
func Start(opts shell.Options) (*Session, error) {
	sh, err := shell.Start(opts)
	if err != nil {
		return nil, err
	}
	s := &Session{shell: sh, name: filepath.Base(opts.Shell), done: make(chan struct{}),
		clients: map[Client]bool{}, cols: 80, rows: 24, delay: flushDelay}
	go s.forward()
	return s, nil
}

// forward sends the shell's events as updates, to its last, Closed.
func (s *Session) forward() {
	for e := range s.shell.Events() {
		s.mu.Lock()
		s.event(e)
		s.mu.Unlock()
		if e, ok := e.(shell.Closed); ok {
			log.Printf("the shell exited (%d)", e.Code)
			close(s.done)
			return
		}
	}
}

// event sends what an event changes. Output is rendered into lines, sent
// later; other updates go now, after them.
func (s *Session) event(e shell.Event) {
	switch e := e.(type) {
	case shell.Output:
		s.write(e.ID, e.Stream, e.Data)
		return
	}
	c := s.command(e.Command())
	if c != nil {
		c.event(e)
	}
	s.flush()
	s.emit(s.toUpdate(e))
}

// Done is closed once the session's shell has exited, and its clients been
// sent closed.
func (s *Session) Done() <-chan struct{} { return s.done }

// Close ends the session, and its shell.
func (s *Session) Close() { s.shell.Close() }

// Handle does what a request from client c says. What's asked of the shell is
// answered by its updates later, which all clients are sent; the rest, by
// updates to c alone.
func (s *Session) Handle(c Client, req protocol.Request) {
	sess, send := s.shell, func(u protocol.Update) { s.reply(c, u) }
	switch r := req.(type) {
	case *protocol.Run:
		s.started(r.ID)
		if err := sess.Run(r.ID, r.Command); err != nil {
			s.mu.Lock()
			s.command(r.ID).end()
			s.emit(protocol.Error{ID: r.ID, Message: err.Error()})
			s.mu.Unlock()
		}
	case *protocol.Input:
		// Input that arrives just after its command ended is dropped.
		if err := sess.Input(r.ID, r.Data); err != nil && err != shell.ErrNotRunning {
			send(protocol.Error{Message: err.Error()})
		}
	case *protocol.Interrupt:
		sess.Interrupt(r.ID)
	case *protocol.Suspend:
		sess.Suspend(r.ID)
	case *protocol.Stop:
		sess.Stop(r.ID)
	case *protocol.EOF:
		if err := sess.EOF(); err != nil {
			send(protocol.Error{Message: "eof: " + err.Error()})
		}
	case *protocol.Resize:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cols, s.rows = r.Cols, r.Rows
		s.shell.Resize(s.cols, s.rows)
	case *protocol.AskLines:
		s.mu.Lock()
		defer s.mu.Unlock()
		if lines, ok := s.lineRange(r.CellOf, r.From, r.To); ok {
			c.Write(protocol.Range{Answers: protocol.Answers{Req: r.Req}, Content: lines})
		} else {
			c.Write(protocol.Range{Answers: protocol.Answers{Req: r.Req}, Message: "These lines are no longer kept."})
		}
	default:
		send(protocol.Error{Message: fmt.Sprintf("unknown request %T", req)})
	}
}

// reply sends a client an update now.
func (s *Session) reply(c Client, u protocol.Update) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.Write(u)
}

// remoteHost is this machine's name, if the user is at another, here over
// ssh; or "" if they're at this one.
func remoteHost() string {
	if os.Getenv("SSH_CONNECTION") == "" {
		return ""
	}
	name, _ := os.Hostname()
	name, _, _ = strings.Cut(name, ".")
	return name
}

// toUpdate is what clients are told of an event. Most updates have its very
// fields.
func (s *Session) toUpdate(e shell.Event) protocol.Update {
	switch e := e.(type) {
	case shell.Ready:
		home, _ := os.UserHomeDir()
		return protocol.Hello{Version: protocol.Version, Shell: s.name, Dir: e.Dir, Home: home, Host: remoteHost()}
	case shell.Exit:
		return protocol.Exit(e)
	case shell.Closed:
		return protocol.Closed(e)
	}
	return protocol.Error{Message: fmt.Sprintf("unknown event %T", e)}
}
