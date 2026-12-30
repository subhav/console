package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/internal/shell"
)

// Not as long as a client that takes nothing may really take.
func init() { sendTimeout = time.Second }

// serveBash serves a session with bash, which ends soon after a client says
// goodbye, on a socket.
func serveBash(t *testing.T) *sessionServer {
	t.Helper()
	return serveBashAt(t, filepath.Join(t.TempDir(), "t.sock"))
}

func serveBashAt(t *testing.T, sock string) *sessionServer {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	s, err := session.Start("t", shell.Options{Shell: "bash", Dir: t.TempDir()}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	d := newSessionServer(shellSession{s}, ln)
	d.bye = 200 * time.Millisecond
	d.exit = func() {}
	go d.accept()
	return d
}

// ended reports whether a session ends within a time.
func (d *sessionServer) ended(within time.Duration) bool {
	select {
	case <-d.s.Done():
		return true
	case <-time.After(within):
		return false
	}
}

// client is a connection to a session.
type testClient struct {
	*net.UnixConn
	t *testing.T
	r *bufio.Reader
}

// ask connects to a session, asking for something.
func ask(t *testing.T, d *sessionServer, what string) *testClient {
	t.Helper()
	conn, err := net.Dial("unix", d.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	io.WriteString(conn, message(what))
	return &testClient{conn.(*net.UnixConn), t, bufio.NewReader(conn)}
}

// next is the next message of a type, past any others.
func (c *testClient) next(want string) []byte {
	c.t.Helper()
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		line, err := c.r.ReadBytes('\n')
		if err != nil {
			c.t.Fatalf("waiting for %s: %v", want, err)
		}
		if messageType(line) == want {
			return line
		}
	}
}

// attach attaches a client to a session.
func attach(t *testing.T, d *sessionServer) *testClient {
	t.Helper()
	c := ask(t, d, "attach")
	c.next("hello")
	return c
}

// A session stays without a client that was lost, and not long without one
// that said goodbye, unless another is there.
func TestAttaching(t *testing.T) {
	d := serveBash(t)
	exited := make(chan bool, 1)
	d.exit = func() { exited <- true }

	attach(t, d).CloseWrite()
	if d.ended(time.Second) {
		t.Fatal("ended with a client lost")
	}
	b, c := attach(t, d), attach(t, d)
	io.WriteString(b, message("bye"))
	b.CloseWrite()
	if d.ended(time.Second) {
		t.Fatal("ended with a client still there")
	}
	// One that takes nothing, as a program floods it, doesn't keep it.
	io.WriteString(c, `{"type":"run","id":1,"command":"printf '\\e[?1049h'; yes"}`+"\n")
	c.next("output")
	time.Sleep(500 * time.Millisecond)
	began := time.Now()
	c = attach(t, d)
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("a client that takes nothing kept the session for %v", took)
	}
	io.WriteString(c, `{"type":"stop","id":1}`+"\n")
	c.next("exit")
	// Detached from, it stays, whatever else its client says as it goes.
	io.WriteString(c, message("detach")+message("bye"))
	c.next("gone")
	if d.ended(time.Second) {
		t.Fatal("ended once detached from")
	}
	e := attach(t, d)
	io.WriteString(e, message("bye"))
	e.CloseWrite()
	if !d.ended(5 * time.Second) {
		t.Fatal("still running after its client said goodbye")
	}
	go d.end()
	<-exited
}

// A private one doesn't stay without its client, though that was only lost.
func TestPrivate(t *testing.T) {
	d := serveBash(t)
	d.setPrivate(true)
	c := ask(t, d, "attach")
	c.next("private")
	line, err := ask(t, d, "info").r.ReadBytes('\n')
	var i Info
	if json.Unmarshal(line, &i); err != nil || !i.Private {
		t.Errorf("%s, %v: want it to say it's private", line, err)
	}
	c.Close()
	if !d.ended(5 * time.Second) {
		t.Fatal("still running after its client was lost")
	}
}

// One to keep stays, as one detached from does; till it's private again.
func TestKeep(t *testing.T) {
	d := serveBash(t)
	d.setPrivate(true)
	// tell attaches, says what, until it's answered with want, and is lost.
	tell := func(what, want string) {
		t.Helper()
		c := attach(t, d)
		io.WriteString(c, message(what))
		c.next(want)
		c.Close()
	}
	tell("keep", "keep")
	if d.ended(time.Second) {
		t.Fatal("ended after keep")
	}
	d.setPrivate(true)
	tell("detach", "gone")
	if d.ended(time.Second) {
		t.Fatal("ended after detach")
	}
	tell("private", "private")
	if !d.ended(5 * time.Second) {
		t.Fatal("still running after it was private again")
	}
}

// Whoever ends a session is kept waiting till its process has exited.
func TestKill(t *testing.T) {
	d := serveBash(t)
	c := ask(t, d, "kill")
	<-d.s.Done()
	time.Sleep(100 * time.Millisecond)
	runtime.GC() // which closes a connection that nothing holds
	c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("told it's gone while the process runs: %v", err)
	}
}

// Whoever watches the sessions is told as one comes, changes and goes.
func TestWatch(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	dir, err := socketDir()
	if err != nil {
		t.Fatal(err)
	}
	told, gone := make(chan []Info, 100), make(chan struct{})
	ended := make(chan struct{})
	go func() {
		watch(dir, gone, func(all []Info) { told <- all })
		close(ended)
	}()
	// until waits to be told of sessions as they're to be.
	until := func(what string, is func([]Info) bool) {
		t.Helper()
		late := time.After(10 * time.Second)
		for {
			select {
			case all := <-told:
				if is(all) {
					return
				}
			case <-late:
				t.Fatalf("never told that %s", what)
			}
		}
	}
	activity := func(want string) func([]Info) bool {
		return func(all []Info) bool { return len(all) == 1 && all[0].Activity.State == want }
	}
	until("there's none", func(all []Info) bool { return len(all) == 0 })
	d := serveBashAt(t, socketPath(dir, "a"))
	d.exit = func() {}
	until("one came", activity("idle"))
	c := attach(t, d)
	until("it's attached to", func(all []Info) bool { return len(all) == 1 && all[0].Attached })
	io.WriteString(c, `{"type":"run","id":1,"command":"read -p 'Name: ' x; false"}`+"\n")
	until("it asks", func(all []Info) bool { return activity("blocked")(all) && all[0].Activity.Text == "Name:" })
	io.WriteString(c, `{"type":"input","id":1,"data":"me\n"}`+"\n")
	until("it failed", activity("error"))
	c.Close()
	until("it's left", func(all []Info) bool { return len(all) == 1 && !all[0].Attached })
	d.end()
	until("it went", func(all []Info) bool { return len(all) == 0 })
	close(gone)
	<-ended
}
