package server

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// script is the line of shell that runs a script of sh's: itself, or on Windows, where
// the line is cmd's, one that has sh run it from a file.
func script(t *testing.T, text string) string {
	if runtime.GOOS != "windows" {
		return text
	}
	path := filepath.Join(t.TempDir(), "agent")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return `sh "` + path + `"`
}

// serveTestAgent serves a session with an agent that's a line of shell.
func serveTestAgent(t *testing.T, command, dir string) *sessionServer {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	a, err := startAgent("a", command, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "a.sock"))
	if err != nil {
		t.Fatal(err)
	}
	d := newSessionServer(a, ln)
	d.bye, d.exit = 200*time.Millisecond, func() {}
	go d.accept()
	return d
}

// joins is a client of a session's, and what it's told of what was said, till
// "live".
func joins(t *testing.T, d *sessionServer) (l *lineConn, said []string) {
	t.Helper()
	conn, err := net.Dial("unix", d.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	l = newLineConn(conn)
	l.send([]byte(message("attach")))
	if hello := reads(t, l); !strings.HasPrefix(hello, `{"type":"agent","session":"a","dir":"`) || strings.Contains(hello, `\`) {
		t.Fatalf("it said %s first", hello)
	}
	for {
		line := reads(t, l)
		if line == strings.TrimSpace(message("live")) {
			return l, said
		}
		said = append(said, line)
	}
}

// reads is the next message: of the agent's, or a client's, as "N FROM MESSAGE".
func reads(t *testing.T, l *lineConn) string {
	t.Helper()
	line, err := l.Read()
	if err != nil {
		t.Fatal(err)
	}
	var s agentSaid
	if json.Unmarshal(line, &s); s.Type == "said" {
		return fmt.Sprintf("%d %s %s", s.N, s.From, s.Message)
	}
	return strings.TrimSpace(string(line))
}

// All that's said is told to each client, and to those that come later, while
// the agent goes on.
func TestAgentGoesOn(t *testing.T) {
	d := serveTestAgent(t, script(t, `echo hello; while read line; do echo "$line"; done`), "/")
	one, _ := joins(t, d)
	one.send([]byte("{\"id\":1}\n"))
	want := []string{`1 client {"id":1}`, `2 agent {"id":1}`}
	for _, w := range want {
		if got := reads(t, one); got != w {
			t.Errorf("got %s, want %s", got, w)
		}
	}
	one.send([]byte(message("detach")))
	reads(t, one) // that it's gone

	two, said := joins(t, d)
	if fmt.Sprint(said) != fmt.Sprint(want) {
		t.Errorf("one that came later was told %q, want %q", said, want)
	}
	three, _ := joins(t, d)
	both := func(want string) {
		for _, l := range []*lineConn{two, three} {
			if got := reads(t, l); got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		}
	}
	two.send([]byte("{\"id\":\"~a\"}\n")) // which isn't kept
	both(`0 agent {"id":"~a"}`)
	two.send([]byte("{\"id\":2}\n"))
	both(`3 client {"id":2}`)
	both(`4 agent {"id":2}`)
	two.send([]byte(message("kill")))
	if !d.ended(5 * time.Second) {
		t.Error("still there after it was killed")
	}
}

// Why it failed is told, even to a client that comes after.
func TestAgentFails(t *testing.T) {
	for _, test := range []struct{ name, command, want string }{
		{"not there", "no-such-agent --acp", "Couldn’t find no-such-agent on this host"},
		{"no interpreter", "/usr/bin/env no-such-node", "no-such-node"},
		{"fails", script(t, "echo why >&2; exit 3"), `exit status 3\nwhy"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && test.name == "no interpreter" {
				t.Skip("there's no env")
			}
			d := serveTestAgent(t, test.command, "/")
			<-d.s.(*agentSession).exited
			l, said := joins(t, d)
			if len(said) == 0 { // it's only now being told
				said = append(said, reads(t, l))
			}
			if len(said) != 1 || !strings.Contains(said[0], test.want) {
				t.Errorf("told %q, want %q", said, test.want)
			}
			if !d.ended(5 * time.Second) {
				t.Error("still there after it said so")
			}
		})
	}
}

// It ends once its client has gone for good, and all it runs with it, even if
// it won't by itself.
func TestAgentEnds(t *testing.T) {
	d := serveTestAgent(t, script(t, "sleep 60 & sleep 60; wait"), "/")
	l, _ := joins(t, d)
	l.send([]byte(message("bye")))
	l.conn.Close()
	if !d.ended(5 * time.Second) {
		t.Fatal("still there after its client went")
	}
}

// What's listed of a conversation is by what's said in it.
func TestAgentTalk(t *testing.T) {
	var talk agentTalk
	for _, step := range []struct{ from, message, want string }{
		{"client", `{"id":"1","method":"session/new","params":{}}`, " idle ''"},
		{"agent", `{"id":"1","result":{"sessionId":"s"}}`, "s idle ''"},
		{"client", `{"id":"2","method":"session/prompt","params":{"sessionId":"s","prompt":[{"type":"image"},{"type":"text","text":"<context ref=\"console:file/a\">\na\n</context>"},{"type":"text","text":"Fix it\nnow"}]}}`, "s working 'Fix it'"},
		{"agent", `{"method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"tool_call","title":"Edit"}}}`, "s working 'Fix it'"},
		{"agent", `{"id":0,"method":"session/request_permission","params":{"sessionId":"s","toolCall":{"title":"git push"}}}`, "s blocked 'Fix it' permission: git push"},
		{"agent", `{"id":1,"method":"elicitation/create","params":{"sessionId":"s","message":"Which?"}}`, "s blocked 'Fix it' permission: git push"},
		{"client", `{"id":0,"result":{}}`, "s blocked 'Fix it' question: Which?"},
		{"client", `{"id":1,"result":{}}`, "s working 'Fix it'"},
		{"agent", `{"method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"session_info_update","title":"Fixes"}}}`, "s working 'Fixes'"},
		{"agent", `{"id":"2","result":{"stopReason":"end_turn"}}`, "s done 'Fixes'"},
		{"client", `{"id":"3","method":"session/prompt","params":{"sessionId":"s","prompt":[]}}`, "s working 'Fixes'"},
		{"agent", `{"id":"3","error":{"code":-1}}`, "s error 'Fixes'"},
		{"client", `{"id":"4","method":"session/load","params":{"sessionId":"t","_meta":{"title":"Other"}}}`, "t idle 'Other'"},
	} {
		talk.heed(step.from, []byte(step.message))
		got := fmt.Sprintf("%s %s '%s'", talk.conversation, talk.activity().State, talk.title)
		if a := talk.activity(); a.Kind != "" {
			got += " " + a.Kind + ": " + a.Text
		}
		if got != step.want {
			t.Errorf("after %s: %s, want %s", step.message, got, step.want)
		}
	}
	if talk.activity() == (protocol.Activity{}) {
		t.Error("it has no activity")
	}
}

// The branch it's on is told as it's joined, and once it has been on another.
func TestAgentBranch(t *testing.T) {
	dir := t.TempDir()
	on := func(branch string) {
		os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
		os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/"+branch+"\n"), 0o644)
	}
	on("main")
	d := serveTestAgent(t, script(t, `while read line; do echo '{"id":1,"result":{"stopReason":"end_turn"}}'; done`), dir)
	l, _ := joins(t, d)
	want := func(branch string) {
		for {
			if line := reads(t, l); strings.HasPrefix(line, `{"type":"status"`) {
				if !strings.Contains(line, `"text":"`+branch+`"`) {
					t.Fatalf("it's on %s, and was said to be %s", branch, line)
				}
				return
			}
		}
	}
	want("main")
	on("fix")
	l.send([]byte(`{"id":1,"method":"session/prompt"}` + "\n"))
	want("fix")
}
