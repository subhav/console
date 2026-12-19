package app

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// A session starts once it says something, past what isn't a message; and
// one that can't start says why.
func TestStart(t *testing.T) {
	sh := func(script string) func() *exec.Cmd {
		return func() *exec.Cmd { return exec.Command("sh", "-c", script) }
	}
	r := &Relay{Command: sh(`echo Welcome to the host; echo '{"type":"hello","version":2}'; cat`)}
	s, err := r.start()
	if err != nil {
		t.Fatal(err)
	}
	if string(s.first) != `{"type":"hello","version":2}` {
		t.Errorf("first %s", s.first)
	}
	s.in.Close()
	s.cmd.Wait()

	for script, want := range map[string]string{
		`echo '{"type":"hello","version":99}'`:                   "version 99",
		`echo it broke >&2; exit 1`:                              "didn't start:\n\nit broke",
		`echo "unknown command \"session\"" >&2; exit 2`:         "older than this one",
		`echo '{"type":"error","message":"bash is stuck"}'; cat`: "",
	} {
		r := &Relay{Command: sh(script), Advice: "Update it."}
		s, err := r.start()
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", script, err)
			} else {
				s.in.Close()
				s.cmd.Wait()
			}
		} else if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", script, err, want)
		}
	}
}

// The first connection takes the session started ahead, once it has,
// rather than starting another; and preparing is tried again until it
// works, and then not again.
func TestPrepare(t *testing.T) {
	prepared := 0
	fail := true
	r := &Relay{Prepare: func() (func() *exec.Cmd, string, error) {
		prepared++
		if fail {
			return nil, "", errors.New("ssh host: exit status 255")
		}
		return func() *exec.Cmd { return exec.Command("sh", "-c", `echo '{"type":"hello","version":2}'; cat`) }, "", nil
	}}
	r.Start()
	if _, err := r.take(); err == nil || !strings.Contains(err.Error(), "255") {
		t.Fatalf("took %v, want the error", err)
	}
	fail = false
	for range 2 {
		s, err := r.take()
		if err != nil {
			t.Fatal(err)
		}
		s.in.Close()
		s.cmd.Wait()
	}
	if prepared != 2 {
		t.Errorf("prepared %d times, want 2", prepared)
	}
}
