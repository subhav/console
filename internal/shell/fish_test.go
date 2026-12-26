package shell

import (
	"strings"
	"testing"
)

// A suspended command says so, as at fish's prompt; again after fg; and what
// runs after it doesn't.
func TestFishSuspend(t *testing.T) {
	h := start(t, "fish")
	for _, cmd := range []string{repeater, "fg"} {
		id := h.begin(cmd)
		h.job(id, "bash")
		if err := h.s.Suspend(id); err != nil {
			t.Fatal(err)
		}
		if e := h.exit(id); !strings.Contains(e.stderr, "fish: Job 1, 'bash -c") || !strings.HasSuffix(e.stderr, "has stopped\n") {
			t.Errorf("%s, suspended: %+v", cmd, e)
		}
	}
	h.check(step{cmd: "true"})
}
