package shell

import (
	"testing"
)

// The shell, as it is with bash.

// What a shell refuses, by when it's asked.
func TestRefused(t *testing.T) {
	h := start(t, "bash")
	want := func(what string, got, want error) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	id := h.begin("sleep 0.3; echo hi")
	want("another command", h.s.Run(100, "true"), ErrBusy)
	if e := h.exit(id); e.stdout != "hi\r\n" {
		t.Errorf("%+v", e)
	}
}
