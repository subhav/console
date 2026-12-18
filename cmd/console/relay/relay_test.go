package relay

import (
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
	r := &Relay{Command: sh(`echo Welcome to the host; echo '{"type":"hello","version":1}'; cat`)}
	s, err := r.start()
	if err != nil {
		t.Fatal(err)
	}
	if string(s.first) != `{"type":"hello","version":1}` {
		t.Errorf("first %s", s.first)
	}
	s.in.Close()
	s.cmd.Wait()

	for script, want := range map[string]string{
		`echo '{"type":"hello","version":99}'`:                   "version 99",
		`echo it broke >&2; exit 1`:                              "didn't start:\n\nit broke",
		`echo flag provided but not defined: -stdio >&2; exit 2`: "older than this one",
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
