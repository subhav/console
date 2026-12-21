package server

import (
	"bufio"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/internal/shell"
)

// A session waits long for a client lost, and not long for one that said
// goodbye; a client attaching takes it from another.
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
	d.bye, d.lost = 200*time.Millisecond, time.Hour
	exited := make(chan int, 1)
	d.exit = func(code int) { exited <- code }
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
	next(b, "gone")
	next(c, "hello")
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
	go d.end(0)
	if code := <-exited; code != 0 {
		t.Errorf("exited %d", code)
	}
}
