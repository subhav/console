package server

import (
	"bytes"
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
	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

// How long a session waits, with no client attached, before it ends: for
// its first; and after a client went on purpose (its window closed, or
// reloaded, to attach again), unless Config says. After one that detached, or was lost (as the
// computer slept, or ssh dropped), it stays till it's ended, unless it's
// private.
const (
	firstWait = time.Minute
	byeWait   = time.Minute
)

// runSession runs session id, started by startSession: its shell, or agent, and a
// socket that clients attach to. It says "ready" on file 3 once they can, or
// why it can't. It exits once the shell does.
func runSession(id string, c Config) {
	// Most of its memory is output it keeps, which has no pointers for the
	// collector to follow: it may as well run often, and have less garbage.
	debug.SetGCPercent(25)
	if c.Shell == "" {
		c.Shell = defaultShell()
	}
	ready := os.NewFile(3, "ready")
	syscall.CloseOnExec(3) // what it runs isn't to hold on to it, as whoever started this reads it to its end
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
	var s runs
	if c.AgentSession {
		s, err = startAgent(id, c.Agent, existing(c.Dir))
	} else {
		s, err = startShell(id, c)
	}
	if err != nil {
		os.Remove(path)
		fail("could not start the session", err)
	}
	d := newSessionServer(s, ln)
	d.log, d.private = logPath(dir, id), c.Private
	if c.KeepClosed > 0 {
		d.bye = time.Duration(c.KeepClosed) * time.Minute
	}
	handleSignals(d.end)
	fmt.Fprintln(ready, "ready")
	ready.Close()
	go d.accept()
	<-s.Done()
	d.end()
}

// runs is what a session runs, a shell (shellSession) or an agent (agentSession),
// as its server has it.
type runs interface {
	// Info is all that it knows of a session's Info.
	Info() Info
	// Join tells a client how things are, and from then on, what changes; till
	// Leave. Heard is a message of that client's.
	Join(*lineConn)
	Heard(c *lineConn, line []byte)
	Leave(*lineConn)
	Log(command int) sessionLog
	// OnChange has f called, soon, each time that Info may have changed. f is not
	// to wait for anything of it.
	OnChange(f func())
	Close()
	Done() <-chan struct{}
}

// A shellSession is a session with a shell, as most are.
type shellSession struct{ *session.Session }

func startShell(id string, c Config) (shellSession, error) {
	helper := helperCommand()
	s, err := session.Start(id, shell.Options{Shell: c.Shell, Dir: existing(c.Dir), Pager: helper, Browser: helper}, c.KeepOutput<<20)
	if err != nil {
		err = fmt.Errorf("%s: %w", c.Shell, err)
	}
	return shellSession{s}, err
}

func (s shellSession) Info() Info                 { return Info{Info: s.Session.Info()} }
func (s shellSession) Join(c *lineConn)           { s.Session.Join(c) }
func (s shellSession) Leave(c *lineConn)          { s.Session.Leave(c) }
func (s shellSession) Log(command int) sessionLog { return logOf(s.Session, command) }

func (s shellSession) Heard(c *lineConn, line []byte) {
	req, err := protocol.DecodeRequest(line)
	var syntaxErr *json.SyntaxError
	switch {
	case errors.As(err, &syntaxErr):
		c.Write(protocol.Error{Message: "malformed request"})
	case err != nil:
		c.Write(protocol.Error{Message: err.Error()})
	default:
		s.Handle(c, req)
	}
}

// absolute is dir, with the home folder for the ~ of one as it's typed.
func absolute(dir string) string {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, dir[1:])
		}
	}
	return dir
}

// existing is dir, or if it's gone, as a new window's may be (the one it
// came from was in it), the nearest folder above it that isn't.
func existing(dir string) string {
	dir = absolute(dir)
	for dir != "" {
		dir = filepath.Clean(dir)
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
	s       runs
	ln      net.Listener
	bye     time.Duration // byeWait, but in tests
	exit    func()        // but in tests, os.Exit(0)
	log     string        // the session's log, removed at its end
	started time.Time

	mu      sync.Mutex
	private bool // see Config
	clients int  // attached
	closing bool // the last said goodbye, or there's been none
	since   time.Time
	timer   *time.Timer

	watching watchers
}

func newSessionServer(s runs, ln net.Listener) *sessionServer {
	d := &sessionServer{s: s, ln: ln, bye: byeWait, exit: func() { os.Exit(0) }, closing: true, started: time.Now()}
	d.since = d.started
	if s != nil {
		s.OnChange(d.watching.changed)
	}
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

// Info is a session's, as console sessions lists it.
type Info struct {
	session.Info
	PID      int    `json:"pid"`
	Agent    string `json:"agent,omitempty"` // for an agent's, the conversation, as it calls that, or "new"
	Started  int64  `json:"started"`         // in ms since the epoch
	Attached bool   `json:"attached"`
	Private  bool   `json:"private,omitempty"` // it's not for others to attach to
	Closing  bool   `json:"closing,omitempty"` // it ends soon, unless a client comes: it's new, or its window closed, or is reloading
	Since    int64  `json:"since,omitempty"`   // when the last client went, in ms since the epoch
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
	case "info":
		l.send(d.info())
		conn.Close()
	case "watch":
		d.watch(l)
	case "log":
		var ask struct{ Command int }
		json.Unmarshal(first, &ask)
		data, _ := json.Marshal(d.s.Log(ask.Command))
		l.send(append(data, '\n'))
		conn.Close()
	case "kill":
		log.Print("killed")
		d.s.Close()
		// The process exits, which closes conn: so whoever asked knows it's
		// gone. Till then this holds on to conn, or the garbage collector
		// would close it.
		l.Read()
	default:
		conn.Close()
	}
}

// info is the session's Info, as a message.
func (d *sessionServer) info() []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	i := d.s.Info()
	i.PID, i.Started, i.Attached, i.Private = os.Getpid(), d.started.UnixMilli(), d.clients > 0, d.private
	if !i.Attached {
		i.Closing, i.Since = d.closing, d.since.UnixMilli()
	}
	data, _ := json.Marshal(i)
	return append(data, '\n')
}

// watch tells a connection what the session's doing, each time that changes,
// until it goes. It says nothing more.
func (d *sessionServer) watch(l *lineConn) {
	defer l.conn.Close()
	changed, stop := d.watching.add()
	defer stop()
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		l.Read()
	}()
	var said []byte
	for {
		if now := d.info(); !bytes.Equal(now, said) {
			l.send(now)
			said = now
		}
		select {
		case <-gone:
			return
		case <-time.After(watchEvery): // a script may run hundreds of commands a second
		}
		select {
		case <-gone:
			return
		case <-d.s.Done():
			return
		case <-changed:
		}
	}
}

// watchEvery is how long a change may wait for others, to be told together.
const watchEvery = 100 * time.Millisecond

// attach makes a connection one of the session's clients, and relays its
// requests to the session until it goes.
func (d *sessionServer) attach(l *lineConn) {
	d.mu.Lock()
	d.clients++
	d.timer.Stop()
	private := d.private
	d.mu.Unlock()
	d.watching.changed()
	if private {
		l.send([]byte(message("private")))
	}
	d.s.Join(l)
	bye, left := false, false // it said it's going on purpose; or to leave the session running
	for !left {
		line, err := l.Read()
		if err != nil {
			break
		}
		switch t := messageType(line); t {
		case "bye":
			bye = true
			continue
		case "detach":
			d.setPrivate(false)
			left = true
			continue
		case "private", "keep":
			d.setPrivate(t == "private")
			l.send([]byte(message(t)))
			continue
		case "kill":
			log.Print("killed")
			d.s.Close()
			continue
		}
		d.s.Heard(l, line)
	}
	d.s.Leave(l)
	d.mu.Lock()
	if d.clients--; d.clients == 0 {
		d.since = time.Now()
		if d.closing = d.private || bye && !left; d.closing {
			d.wait(d.bye)
		}
	}
	d.mu.Unlock()
	d.watching.changed()
	if left { // now that it's listed as detached
		l.Write(protocol.Gone{Message: "Detached: the session is still running."})
	}
	l.conn.Close()
}

func (d *sessionServer) setPrivate(private bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.private = private
	d.watching.changed()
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

// handleSignals makes SIGINT, SIGTERM and SIGHUP call end, so the shell
// doesn't outlive the session, and keeps SIGPIPE from killing it first.
//
// What's to be ignored is handled instead, by doing nothing: a process that's
// started inherits what's ignored, so every program would ignore ^C. That goes
// too for signals this process was started with ignored.
func handleSignals(end func()) {
	quit := make(chan os.Signal, 1)
	for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		if signal.Ignored(sig) {
			signal.Notify(make(chan os.Signal, 1), sig)
		} else if sig != syscall.SIGQUIT {
			signal.Notify(quit, sig)
		}
	}
	// A write to a client that's gone is then only an error (EPIPE).
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	go func() {
		sig := <-quit
		log.Printf("%v: ending the session", sig)
		end()
	}()
}
