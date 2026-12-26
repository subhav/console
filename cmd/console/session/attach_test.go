package session

import (
	"testing"
)

// The oldest commands are forgotten, and what's still said of them ignored.
func TestForget(t *testing.T) {
	s, _ := testSession(2)
	for id := range maxCommands + 1 {
		s.started(id + 1)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.commands); n != maxCommands || s.command(1) != nil {
		t.Errorf("%d commands kept", n)
	}
	s.event(out("stdout", "a"))
}
