package launch

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Watched, the windows are idle if none connects at first, or then once
// there's a gap with none, which a reload (one closing, the next opening)
// isn't. A connection lost without a goodbye is waited for longer.
func TestWindowsIdle(t *testing.T) {
	isIdle := func(idle <-chan struct{}) bool {
		time.Sleep(100 * time.Millisecond)
		select {
		case <-idle:
			return true
		default:
			return false
		}
	}
	var o windows
	idle := o.watch(50*time.Millisecond, 50*time.Millisecond, time.Hour)
	o.add()
	if isIdle(idle) {
		t.Fatal("idle with a window open")
	}
	o.goodbye()
	o.remove()
	o.add() // a reload
	if isIdle(idle) {
		t.Fatal("idle across a reload")
	}
	o.byeAt = time.Time{} // long ago
	o.remove()            // lost, as the computer sleeps
	if isIdle(idle) {
		t.Fatal("idle soon after a window was lost")
	}
	o.goodbye() // after the connection closed: the window went after all
	if !isIdle(idle) {
		t.Fatal("not idle after the last window said goodbye")
	}

	var none windows
	if !isIdle(none.watch(50*time.Millisecond, time.Hour, time.Hour)) {
		t.Error("not idle with no window ever open")
	}
}

// A session starts once it says something, past what isn't a message; and
// one that can't start says why.
func TestStart(t *testing.T) {
	sh := func(script string) func() *exec.Cmd {
		return func() *exec.Cmd { return exec.Command("sh", "-c", script) }
	}
	l := &launcher{command: sh(`echo Welcome to the host; echo '{"type":"hello","version":1}'; cat`)}
	s, err := l.start()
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
		`echo flag provided but not defined: -stdio >&2; exit 2`: "older than this launcher",
		`echo '{"type":"error","message":"bash is stuck"}'; cat`: "",
	} {
		l := &launcher{command: sh(script), advice: "Update it."}
		s, err := l.start()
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
