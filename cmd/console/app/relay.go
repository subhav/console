// The relay: each page's connection, relayed to a session of its own.

package app

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/hashicorp/yamux"
)

// Version is the version of the session protocol (protocol.Version) that
// the client speaks.
const Version = 3

// A Relay relays a session to each page: a new one, or the one the page names,
// which it had before (reloaded, or reconnecting).
type Relay struct {
	// Console finds the console where sessions run, before the first.
	Console func() (*remote, error)
	// Args are new sessions' flags, for console server.
	Args []string
	// Settings returns the user's current settings.
	Settings func() appSettings
	// Remote is whether the host is another machine.
	Remote bool

	connecting sync.Mutex                 // held while connecting, and to read these
	console    *remote                    // nil at first
	conn       *connection                // nil at first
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
		a.s, a.err = r.open(r.startMessage(place{}))
		if a.err != nil {
			log.Print(a.err)
		}
	}()
}

// startMessage is the message that asks the host for a new session at a place.
//
// What the place says comes first, then the -dir and -shell flags, then the
// user's settings. The host already has the flags, so what they set is left
// out here.
func (r *Relay) startMessage(at place) map[string]any {
	defaults := r.sessionDefaults()
	return map[string]any{
		"type":            "start",
		"agent":           at.Agent != "",
		"dir":             cmp.Or(at.Dir, defaults.Folder),
		"shell":           at.Shell,
		"preferredShells": defaults.Shell, // separate, as the host may not have them
		"keepOutput":      defaults.KeepOutput,
		"keepClosed":      defaults.KeepClosed,
	}
}

// sessionDefaults returns the user's settings for new sessions, without those
// that a flag overrides.
func (r *Relay) sessionDefaults() sessionDefaults {
	defaults := r.settings().sessionDefaults
	for _, arg := range r.Args {
		switch {
		case strings.HasPrefix(arg, "-dir="):
			defaults.Folder = ""
		case strings.HasPrefix(arg, "-shell="):
			defaults.Shell = nil
		}
	}
	return defaults
}

func (r *Relay) settings() appSettings {
	if r.Settings == nil {
		return appSettings{}
	}
	return r.Settings()
}

// session is the one that's asked for.
func (r *Relay) session(at place) (*session, error) {
	switch {
	case at.Session != "":
		s, err := r.open(map[string]any{"type": "attach", "session": at.Session})
		if err == nil {
			s.used.Store(true) // for all that's known
		}
		return s, err
	case at.Dir != "" || at.Shell != "" || at.Agent != "":
		return r.open(r.startMessage(at))
	}
	return r.take()
}

// serve relays the session at a place to a page, both ways, for as long as both
// last.
func (r *Relay) serve(p page, at place) {
	s, err := r.session(at)
	if err != nil {
		sendError(p, err)
		return
	}
	// The session's messages, to the page, until it ends.
	go func() {
		defer p.Close()
		for msg := s.first; ; {
			if err := s.heed(msg); err != nil {
				sendError(p, err)
				break
			}
			if p.Send(msg) != nil {
				break
			}
			var err error
			if msg, err = readMessage(s.out); err != nil {
				break
			}
		}
		s.end()
	}()
	// The page's requests, to the session.
	err = fromPage(p, s.stream, func(line []byte) bool {
		switch {
		case bytes.Equal(line, []byte(`{"type":"used"}`)): // of a session that isn't a shell's: only for us
			s.used.Store(true)
			return false
		case bytes.HasPrefix(line, []byte(`{"type":"run"`)):
			s.used.Store(true)
		case bytes.HasPrefix(line, []byte(`{"type":"bye"`)):
			s.closed.Store(true)
		case bytes.Equal(line, []byte(`{"type":"leave"}`)): // and the page is done with it: it closes once the session has
			s.closed.Store(true)
			r.leave(s)
			return false
		}
		return true
	})
	if err != nil && !errors.Is(err, errLost) {
		r.leave(s)
	}
	s.stream.Close()
}

// fromPage writes a page's messages to a stream, a line each, until the page
// goes, which it returns how; or the stream does. Each goes to passes first,
// which says whether it's for the stream.
func fromPage(p page, stream io.Writer, passes func(line []byte) bool) error {
	for {
		msg, err := p.Receive()
		if err != nil {
			return err
		}
		var line bytes.Buffer
		if json.Compact(&line, msg) != nil {
			continue
		}
		if !passes(line.Bytes()) {
			continue
		}
		line.WriteByte('\n')
		if _, err := stream.Write(line.Bytes()); err != nil {
			return nil
		}
	}
}

// watch tells a page of the host's sessions, each time they change, for as long
// as both last.
func (r *Relay) watch(p page) {
	c, s, err := r.ask(map[string]any{"type": "watch"})
	if err != nil {
		sendError(p, err)
		return
	}
	go func() {
		p.Receive() // it says nothing more, but goes
		s.stream.Close()
	}()
	for msg := s.first; err == nil && p.Send(msg) == nil; {
		msg, err = readMessage(s.out)
	}
	s.stream.Close()
	c.release()
}

// sendError tells a page why it has no session.
func sendError(p page, err error) {
	log.Print(err)
	msg, _ := json.Marshal(map[string]string{"type": "error", "message": err.Error()})
	p.Send(msg)
}

// take is a session for a new connection: the one started ahead, once it
// has, or else a new one.
func (r *Relay) take() (*session, error) {
	r.mu.Lock()
	a := r.next
	r.next = nil
	r.mu.Unlock()
	if a == nil {
		return r.open(r.startMessage(place{}))
	}
	<-a.done
	return a.s, a.err
}

// A session is one on the host, on a stream of its connection, which relays
// it to one page.
type session struct {
	stream *yamux.Stream
	out    *bufio.Reader // the stream's
	began  time.Time     // as it was asked for
	first  []byte        // its first message, read by open
	ended  chan struct{} // closed once the host is done with it
	used   atomic.Bool   // something's been run in it
	closed atomic.Bool   // its tab was, by the user
}

// heed checks a message of the session's that's its hello: that it speaks the
// client's version of their protocol. That's its first message, unless its
// shell has yet to start. How long that took is logged: most of it may be the
// user's own startup files.
func (s *session) heed(msg []byte) error {
	if !bytes.HasPrefix(msg, []byte(`{"type":"hello"`)) {
		return nil
	}
	var hello struct{ Version int }
	json.Unmarshal(msg, &hello)
	if hello.Version != Version {
		return fmt.Errorf("The console there speaks version %d of its protocol, and this one %d: update the older", hello.Version, Version)
	}
	log.Printf("its shell was ready in %v", time.Since(s.began).Round(time.Millisecond))
	return nil
}

// leave ends the relay of a session whose page went on purpose, which it needn't
// wait long for; or if the user has windows leave theirs running, detaches from
// it. A shell that nothing's been run in, or that they've closed, is no loss.
func (r *Relay) leave(s *session) {
	if s.used.Load() && !s.closed.Load() && r.settings().keeps(r.Remote) {
		s.say("detach")
	} else {
		s.say("bye")
	}
	s.stream.Close()
}

func (s *session) say(message string) { io.WriteString(s.stream, `{"type":"`+message+`"}`+"\n") }

// bye tells the session that nothing's to come of it, and ends the relay.
func (s *session) bye() {
	s.say("bye")
	s.stream.Close()
}

// end ends the relay, and waits for the host to have done so. Whoever reads
// the session's messages calls it, once.
func (s *session) end() {
	s.stream.Close()
	io.Copy(io.Discard, s.out)
	close(s.ended)
}

// Close leaves every session relayed, as the app exits, waits a
// little for them to hear it, and closes the connection.
func (r *Relay) Close() {
	r.mu.Lock()
	all := slices.Collect(maps.Keys(r.running))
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
			r.leave(s)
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
		if r.conn != nil {
			r.conn.mux.Close()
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
// first, if it must; and if there was a connection, but it turns out to be lost,
// connects again.
func (r *Relay) ask(ask map[string]any) (*connection, *session, error) {
	c, fresh, err := r.connection()
	if err != nil {
		return nil, nil, err
	}
	s, err := c.open(ask)
	if err != nil && !fresh {
		if c, _, err = r.connection(); err != nil {
			return nil, nil, err
		}
		s, err = c.open(ask)
	}
	return c, s, err
}

// open opens a session, as ask says: a new one, or one to attach to.
func (r *Relay) open(ask map[string]any) (*session, error) {
	began := time.Now()
	c, s, err := r.ask(ask)
	if err == nil {
		s.began = began
		log.Printf("a session answered in %v", time.Since(began).Round(time.Millisecond))
		err = s.heed(s.first)
	}
	if err != nil {
		if s != nil {
			s.bye()
			go s.end()
		}
		return nil, err
	}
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
		r.rest(c)
	}()
	return s, nil
}

// rest stops forwarding ports, and closes the connection, if there's no session
// for a while.
func (r *Relay) rest(c *connection) {
	c.release()
	time.AfterFunc(linger, func() {
		r.mu.Lock()
		idle := len(r.running) == 0
		r.mu.Unlock()
		if idle {
			r.forwards.stopAll() // which may have kept it
			c.release()
		}
	})
}

// connected is the connection to the host, or nil if there's none. While it's
// connecting, it waits.
func (r *Relay) connected() *connection {
	r.connecting.Lock()
	defer r.connecting.Unlock()
	if r.conn == nil || r.conn.mux.IsClosed() {
		return nil
	}
	return r.conn
}

// connection is the connection to the host, and whether it's new. The first may
// have to copy the console there, which can take a while: it's made with the
// window open, which says it's connecting. What fails is tried again for the
// next page.
func (r *Relay) connection() (c *connection, fresh bool, err error) {
	r.connecting.Lock()
	defer r.connecting.Unlock()
	if r.conn != nil && !r.conn.mux.IsClosed() {
		return r.conn, false, nil
	}
	if r.console == nil {
		if r.console, err = r.Console(); err != nil {
			return nil, false, err
		}
	}
	if c, err = connect(r.console, r.Args, r.child.Store); err != nil {
		return nil, false, err
	}
	r.conn = c
	return c, true, nil
}

// readMessage reads the next message. Other lines are logged and skipped:
// over ssh, a host's startup files may say things before the console starts.
func readMessage(from *bufio.Reader) ([]byte, error) {
	for {
		line, err := from.ReadBytes('\n')
		if err != nil {
			return nil, err // and what there is of a line isn't one
		}
		if line = bytes.TrimSpace(line); len(line) > 0 {
			if line[0] == '{' {
				return line, nil
			}
			log.Printf("not a message: %s", line)
		}
	}
}

// tail keeps the last few lines written to it.
type tail struct{ buf []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

// String is the lines kept, after a colon, or "".
func (t *tail) String() string {
	s := strings.TrimSpace(string(t.buf))
	if s == "" {
		return ""
	}
	return ":\n\n" + s
}
