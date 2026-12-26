package server

import (
	"io"
	"strings"
	"testing"
	"time"
)

// An agent is what's between "agent", which says it started, and an error, if
// it fails.
func TestAgent(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	for _, test := range []struct{ name, command, in, want string }{
		{"relayed", "cat", `{"id":1}` + "\n", `{"type":"agent"}` + "\n" + `{"id":1}` + "\n"},
		{"in its folder", "pwd", "", `{"type":"agent"}` + "\n/\n"},
		{"not there", "no-such-agent --acp", "", "There’s no no-such-agent on this host."},
		{"fails", "echo why >&2; exit 3", "", `exit status 3\nwhy"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out strings.Builder
			serveAgent(test.command, "/", strings.NewReader(test.in), &out)
			if got := out.String(); !strings.Contains(got, test.want) {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

// It ends with its client, and all it runs with it, even if it won't by itself.
func TestAgentEnds(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	in, client := io.Pipe()
	out, said := io.Pipe()
	done := make(chan struct{})
	go func() {
		serveAgent("sleep 60 & echo $!; wait", "/", in, said)
		said.Close()
		close(done)
	}()
	buf := make([]byte, 100)
	n, _ := io.ReadFull(out, buf[:len(message("agent"))+2])
	client.Close()
	go io.Copy(io.Discard, out)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("still there after its client went; it said %q", buf[:n])
	}
}
