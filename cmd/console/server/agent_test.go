package server

import (
	"bufio"
	"io"
	"strings"
	"testing"
	"time"
)

// An agent is what's between "agent", which says it started, after what's said
// of the host, and an error, if it fails.
func TestAgent(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	const hello = "}\n" + `{"type":"agent","dir":"/"}` + "\n"
	for _, test := range []struct{ name, command, in, want string }{
		{"relayed", "cat", `{"id":1}` + "\n", hello + `{"id":1}` + "\n"},
		{"in its folder", "pwd", "", hello + "/\n"},
		{"not there", "no-such-agent --acp", "", "Couldn’t find no-such-agent on this host"},
		{"its interpreter isn’t there", "/usr/bin/env no-such-node", "", "no-such-node"},
		{"fails", "echo why >&2; exit 3", "", `exit status 3\nwhy"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out strings.Builder
			serveAgent(test.command, "/gone/since", strings.NewReader(test.in), &out)
			if got := out.String(); !strings.HasPrefix(got, `{"type":"host"`) || !strings.Contains(got, test.want) {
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
	lines := bufio.NewReader(out)
	lines.ReadString('\n') // of the host
	hello, _ := lines.ReadString('\n')
	pid, _ := lines.ReadString('\n')
	client.Close()
	go io.Copy(io.Discard, out)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("still there after its client went; it said %q", hello+pid)
	}
}
