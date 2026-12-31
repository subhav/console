package shell

import (
	"os"
	"strings"
	"testing"
	"time"
)

// suggest asks for fish's suggestion for line.
func (h *harness) suggest(line string) (req int) {
	h.t.Helper()
	req = h.next()
	if err := h.s.Suggest(req, line); err != nil {
		h.t.Fatal(err)
	}
	return req
}

// suggested is fish's suggestion for line.
func (h *harness) suggested(line string) string {
	h.t.Helper()
	req := h.suggest(line)
	return until(h, func(e Suggestion) bool { return e.Req == req }).Line
}

// Typing runs nothing, though completing with Tab may: git's completions run
// git, which runs what the repo's config says to.
func TestFishSuggestRunsNothing(t *testing.T) {
	h := start(t, "fish")
	h.run(`complete -c probe -f -a '(touch ran; echo word)'`)
	h.run(`complete -c probe -n 'touch ran' -a other`)
	h.run(`git init -q; echo '#!/bin/sh'\n'touch ran' >hook; chmod +x hook; git config core.fsmonitor ./hook`)
	for _, line := range []string{"probe ", "probe w", "echo; probe ", "echo (probe ", "git add ", "git checkout ", "ls (touch ran)/"} {
		h.suggested(line)
		if os.Remove(h.home+"/ran") == nil {
			t.Errorf("typing %q ran something", line)
		}
	}
}

// Suggestions asked for at each key typed don't pile up: those overtaken
// by the next are answered empty at once, and the last is worked out.
func TestFishSuggestionsDontQueue(t *testing.T) {
	h := start(t, "fish")
	h.run("echo nosuchcommand-was-here")
	line := "echo nosuchcommand"
	last := 0
	for i := range line {
		last = h.suggest(line[:i+1])
	}
	answered := map[int]string{}
	for len(answered) < len(line) {
		e := until(h, func(Suggestion) bool { return true })
		answered[e.Req] = e.Line
	}
	if got := answered[last]; got != "echo nosuchcommand-was-here" {
		t.Errorf("the last: %q", got)
	}
	// At most the first and last went to fish.
	worked := 0
	for req, line := range answered {
		if line != "" && req != last {
			worked++
		}
	}
	if worked > 1 {
		t.Errorf("%d overtaken suggestions were worked out: %v", worked, answered)
	}
	h.alive()
}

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

// A shell that isn't ready in time is stuck, and says what it wrote, to either
// stream.
func TestFishStuck(t *testing.T) {
	old := StartTimeout
	StartTimeout = 500 * time.Millisecond
	t.Cleanup(func() { StartTimeout = old })
	for config, wrote := range map[string]string{
		"echo 'Pick a theme:'\nread choice\n": "Pick a theme:",
		"echo oops >&2\nread choice\n":        "oops",
	} {
		h := open(t, Options{Shell: "fish", Dir: newHome(t, files{rcfile["fish"]: config})})
		e := until(h, func(Stuck) bool { return true })
		if !strings.Contains(e.Wrote, wrote) || len(logged[Ready](h)) != 0 {
			t.Errorf("%+v", h.log)
		}
	}
}

// A command run while fish works out a completion or suggestion doesn't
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
		suggestion := h.suggest(line)
		time.Sleep(200 * time.Millisecond)
		start := time.Now()
		h.alive()
		if d := time.Since(start); d > time.Second {
			t.Errorf("%q: waited %v", line, d)
		}
		if !seen(h, func(e Completions) bool { return e.Req == completion && len(e.Items) == 0 }) ||
			!seen(h, func(e Suggestion) bool { return e.Req == suggestion && e.Line == "" }) {
			t.Errorf("%q: not both answered with none: %+v", line, h.log)
		}
	}
	// Completion still works.
	if e := h.complete("string spl"); len(e.Items) == 0 {
		t.Errorf("after: %+v", e)
	}
}

// A function that fish was loading as it was interrupted isn't gone for good.
func TestFishInterruptedLoading(t *testing.T) {
	h := startIn(t, "fish", newHome(t, files{".config/fish/functions/late.fish": `if not test -e ~/tried
    touch ~/tried
    while true; end
end
function late; echo ok; end`}))
	h.run("complete -c spin -f -a '(late)'")
	if err := h.s.Complete(h.next(), 0, "spin "); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	h.alive()
	h.check(step{cmd: "test -e ~/tried; and late", stdout: "ok\r\n"})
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
