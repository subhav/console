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

// A session stays without a client that was lost, and not long without one
// that said goodbye, unless another is there.
func TestAttaching(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, err := session.Start("t", shell.Options{Shell: "bash", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	path := filepath.Join(t.TempDir(), "t.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	d := newSessionServer(s, ln)
	d.bye = 200 * time.Millisecond
	exited := make(chan bool, 1)
	d.exit = func() { exited <- true }
	go d.accept()

	type conn struct {
		net.Conn
		r *bufio.Reader
	}
	attach := func() conn {
		c, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(c, message("attach"))
		return conn{c, bufio.NewReader(c)}
	}
	next := func(c conn, want string) {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(10 * time.Second))
		for {
			line, err := c.r.ReadBytes('\n')
			if err != nil {
				t.Fatalf("waiting for %s: %v", want, err)
			}
			if messageType(line) == want {
				return
			}
		}
	}
	gone := func(after time.Duration) bool {
		select {
		case <-s.Done():
			return true
		case <-time.After(after):
			return false
		}
	}

	a := attach()
	next(a, "hello")
	a.Conn.(*net.UnixConn).CloseWrite()
	if gone(time.Second) {
		t.Fatal("ended with a client lost")
	}
	b := attach()
	next(b, "hello")
	c := attach()
	next(c, "hello")
	io.WriteString(b, message("bye"))
	b.Conn.(*net.UnixConn).CloseWrite()
	if gone(time.Second) {
		t.Fatal("ended with a client still there")
	}
	// One that takes nothing, as a program floods it, doesn't keep it.
	io.WriteString(c, `{"type":"run","id":1,"command":"printf '\\e[?1049h'; yes"}`+"\n")
	next(c, "output")
	time.Sleep(500 * time.Millisecond)
	began := time.Now()
	c = attach()
	next(c, "hello")
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("a client that takes nothing kept the session for %v", took)
	}
	io.WriteString(c, `{"type":"stop","id":1}`+"\n")
	next(c, "exit")
	// Detached from, it stays, whatever else its client says as it goes.
	io.WriteString(c, message("detach")+message("bye"))
	next(c, "gone")
	if gone(time.Second) {
		t.Fatal("ended once detached from")
	}
	e := attach()
	next(e, "hello")
	io.WriteString(e, message("bye"))
	e.Conn.(*net.UnixConn).CloseWrite()
	if !gone(5 * time.Second) {
		t.Fatal("still running after its client said goodbye")
	}
	go d.end()
	<-exited
}

// A private one doesn't stay without its client, though that was only lost.
func TestPrivate(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, err := session.Start("t", shell.Options{Shell: "bash", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := newSessionServer(s, nil)
	d.private, d.bye = true, 200*time.Millisecond
	ask := func(what string) net.Conn {
		ours, its := net.Pipe()
		go d.serve(its)
		io.WriteString(ours, message(what))
		return ours
	}
	c := ask("attach")
	if line, err := bufio.NewReader(c).ReadBytes('\n'); err != nil || messageType(line) != "private" {
		t.Fatalf("%s, %v", line, err)
	}
	line, err := bufio.NewReader(ask("info")).ReadBytes('\n')
	var i Info
	if json.Unmarshal(line, &i); err != nil || !i.Private {
		t.Errorf("%s, %v: want it to say it's private", line, err)
	}
	c.Close()
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("still running after its client was lost")
	}
}

// One to keep stays, as one detached from does; till it's private again.
func TestKeep(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, err := session.Start("t", shell.Options{Shell: "bash", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := newSessionServer(s, nil)
	d.private, d.bye = true, 200*time.Millisecond
	// tell attaches, says what, until it's answered with want, and is lost.
	tell := func(what, want string) {
		t.Helper()
		ours, its := net.Pipe()
		defer ours.Close()
		go d.serve(its)
		ours.SetDeadline(time.Now().Add(10 * time.Second))
		io.WriteString(ours, message("attach"))
		go io.WriteString(ours, message(what))
		for r := bufio.NewReader(ours); ; {
			line, err := r.ReadBytes('\n')
			if err != nil {
				t.Fatalf("waiting for %s: %v", want, err)
			}
			if messageType(line) == want {
				return
			}
		}
	}
	stays := func(after string) {
		t.Helper()
		select {
		case <-s.Done():
			t.Fatalf("ended after %s", after)
		case <-time.After(time.Second):
		}
	}
	tell("keep", "keep")
	stays("keep")
	d.setPrivate(true)
	tell("detach", "gone")
	stays("detach")
	tell("private", "private")
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("still running after it was private again")
	}
}

// Whoever ends a session is kept waiting till its process has exited.
func TestKill(t *testing.T) {
	s, err := session.Start("t", shell.Options{Shell: "bash", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "t.sock"))
	if err != nil {
		t.Fatal(err)
	}
	d := newSessionServer(s, ln)
	d.exit = func() {}
	go d.accept()
	c, err := net.Dial("unix", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, message("kill"))
	<-s.Done()
	time.Sleep(100 * time.Millisecond)
	runtime.GC() // which closes a connection that nothing holds
	c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("told it's gone while the process runs: %v", err)
	}
}
