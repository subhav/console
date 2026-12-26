package shell

import (
	"strings"
	"testing"
	"time"
)

const canonical = `stty -a | string match -q -r -- '(^| )icanon( |$)' && echo on || echo off`

// Back in its loop after an interruption, fish served from its line
// editor, which leaves its own raw modes: the next command starts with the
// usual ones all the same, as a password prompt (sudo's) keeps them.
func TestFishModesAfterInterrupt(t *testing.T) {
	h := start(t, "fish")
	h.run(`complete -c spin -f -a '(while true; end)'`)
	if err := h.s.Complete(h.next(), 0, "spin "); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	h.check(step{cmd: canonical, stdout: "on\r\n"})
	id := h.begin("while true; end")
	time.Sleep(300 * time.Millisecond)
	h.s.Interrupt(id)
	h.exit(id)
	h.check(step{cmd: canonical, stdout: "on\r\n"})
}

// A command run while fish works out a completion doesn't
// wait for it: fish drops it, answering nothing.
func TestFishRunInterruptsCompletion(t *testing.T) {
	h := start(t, "fish")
	h.run(`function __slow; while true; end; end
complete -c spin -f -a '(__slow)'
complete -c nap -f -a '(sleep 30; echo late)'`)
	for _, line := range []string{"spin ", "nap "} {
		completion := h.next()
		if err := h.s.Complete(completion, 0, line); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		start := time.Now()
		h.alive()
		if d := time.Since(start); d > time.Second {
			t.Errorf("%q: waited %v", line, d)
		}
		if !seen(h, func(e Completions) bool { return e.Req == completion && len(e.Items) == 0 }) {
			t.Errorf("%q: not answered with none: %+v", line, h.log)
		}
	}
	// Completion still works.
	if e := h.complete("string spl"); len(e.Items) == 0 {
		t.Errorf("after: %+v", e)
	}
}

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
