package app

import (
	"io"
	"net"
	"strconv"
	"testing"
)

// A port of the host's is the same here, or if that's taken, another; till it's
// stopped, and what's connected with it.
func TestForward(t *testing.T) {
	r := &Relay{Console: func() (*remote, error) { return &remote{run: fakeHost("")}, nil }}
	if _, err := r.Forward(5173); err != errLost {
		t.Errorf("with no connection: %v", err)
	}
	s, err := r.open(map[string]any{"type": "start"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	go s.end()

	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := taken.Addr().(*net.TCPAddr).Port
	p, err := r.Forward(port)
	if err != nil || !p.New || p.Here == port {
		t.Fatalf("a port that's taken: %+v, %v", p, err)
	}
	r.forwards.stop(port)
	taken.Close()

	p, err = r.Forward(port)
	if err != nil || p != (Port{There: port, Here: port, New: true}) {
		t.Fatalf("one that's free: %+v, %v", p, err)
	}
	if again, err := r.Forward(port); err != nil || again.New || again.Here != port {
		t.Errorf("again: %+v, %v", again, err)
	}
	for _, host := range []string{"127.0.0.1", "localhost"} {
		conn, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(p.Here)))
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(conn, "hello")
		conn.(*net.TCPConn).CloseWrite()
		if got, err := io.ReadAll(conn); string(got) != "hello, it said" {
			t.Errorf("%s: %q, %v", host, got, err)
		}
		conn.Close()
	}

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p.Here)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r.forwards.stop(port)
	if _, err := io.ReadAll(conn); err != nil && !isReset(err) {
		t.Error(err)
	}
	if _, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p.Here))); err == nil {
		t.Error("it's still listening")
	}
	if left := r.forwards.list(); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
}

func isReset(err error) bool {
	_, ok := err.(*net.OpError)
	return ok
}
