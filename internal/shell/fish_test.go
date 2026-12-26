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

// startFish starts fish in a new home, with a config.
func startFish(t *testing.T, config string) *harness {
	t.Helper()
	return startIn(t, "fish", newHome(t, files{rcfile["fish"]: config}))
}

// What a command leaves for the next, as at a prompt.
func TestFishCarriesOver(t *testing.T) {
	start(t, "fish").check(
		step{"false | true", "", "", 0},
		step{"echo $pipestatus $status", "1 0 0\r\n", "", 0},
		step{"false", "", "", 1},
		step{"echo $status", "1\r\n", "", 0},
		step{"set foo 1; set -g bar 2; function hi; echo hi; end; cd /", "", "", 0},
		step{"echo $foo $bar (hi) $PWD", "1 2 hi /\r\n", "", 0},
		step{"for i in 1 2\n  echo line $i\nend", "line 1\r\nline 2\r\n", "", 0},
		step{"sleep 0.3", "", "", 0},
		step{"test $CMD_DURATION -ge 250; and echo long", "long\r\n", "", 0},
		step{"echo $argv", "\r\n", "", 0},
		step{"command ls -d /dev/fd/{4,5,6,7,8,9,10,11,12} 2>/dev/null | cat", "", "", 0}, // Go's pipes aren't the command's
	)
}

func TestFishMalformed(t *testing.T) {
	h := start(t, "fish")
	for _, cmd := range []string{"echo (", "echo 'open", "nosuchcommand", "for f in a b", "echo )"} {
		if e := h.run(cmd); e.Code == 0 || e.stderr == "" {
			t.Errorf("%q: %+v", cmd, e)
		}
	}
	for _, cmd := range []string{"", "  ", "# a comment"} {
		h.run(cmd)
	}
	h.alive()
}

func TestFishInputAndPasswordMode(t *testing.T) {
	h := start(t, "fish")
	id := h.begin(`read -s -P "pw: " pw; echo "got $pw"`)
	// fish's read is its own line editor, with the terminal in raw mode.
	h.mode(id, readsKeys)
	time.Sleep(100 * time.Millisecond)
	h.input(id, "secret\r")
	if e := h.exit(id); !strings.Contains(e.stdout, "got secret") {
		t.Errorf("%+v", e)
	}
	// A program's password prompt, as sudo's: the terminal is the program's,
	// so it's seen as one, with echo off and lines on.
	id = h.begin(`sh -c 'stty -echo; read pw; stty echo; echo "got $pw"'`)
	h.mode(id, readsSecret)
	h.input(id, "secret\r")
	if e := h.exit(id); !strings.Contains(e.stdout, "got secret") {
		t.Errorf("%+v", e)
	}
}

func TestFishComplete(t *testing.T) {
	h := startIn(t, "fish", newHome(t, files{"my dir/": "", "my file": ""}))
	h.completes("ls my", "my", Completion{Label: "my dir/", Insert: `my\ dir/`, NoSpace: true})
	h.completes("ls my", "my", Completion{Label: "my file", Insert: `my\ file`})
	if e := h.complete("ls 'my f"); len(e.Items) != 1 || e.Word != "'my f" || e.Items[0].Insert != "'my file" {
		t.Errorf("quoted: word %q, items %+v", e.Word, e.Items)
	}
	if e := h.complete("string spl"); len(e.Items) == 0 || e.Items[0].Label != "split" && e.Items[0].Label != "split0" {
		t.Errorf("string: %+v", e.Items)
	}
	// They come with fish's descriptions.
	h.run("complete -c ls -l colorful -d 'In color'")
	if e := h.complete("ls --colorf"); len(e.Items) == 0 || e.Items[0].Detail != "In color" {
		t.Errorf("descriptions: %+v", e.Items)
	}
	h.alive() // the command line was left empty
}

func TestFishSuggest(t *testing.T) {
	h := startIn(t, "fish", newHome(t, files{"somewhere/": "", "notes.txt": ""}))
	for _, cmd := range []string{"echo first one", "echo second one", "nosuchprogram --flag", "cd somewhere", "cd .."} {
		h.run(cmd)
	}
	os.Remove(h.home + "/somewhere")

	for line, want := range map[string]string{
		"echo f":         "echo first one",  // from history, newest first
		"echo":           "echo second one", // the newest
		"nosuch":         "",                // a command that doesn't run here
		"cd some":        "",                // a directory that's gone, and none to complete
		"ls not":         "ls notes.txt",    // completed, from no history
		"echo; ls not":   "echo; ls notes.txt",
		"echo $FISH_VER": "echo $FISH_VERSION",
		"fish_add_p":     "fish_add_path",
		"echo 'f":        "", // not after an open quote
		"":               "",
	} {
		if got := h.suggested(line); got != want {
			t.Errorf("%q: suggested %q, want %q", line, got, want)
		}
	}
	h.alive() // the command line was left empty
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

// startExecedAgain starts fish with a config that has bash load ~/.profile and
// exec fish again, which then hasn't got the init command, as some do.
func startExecedAgain(t *testing.T) *harness {
	t.Helper()
	return startIn(t, "fish", newHome(t, files{
		".profile": "export FROM_PROFILE=yes\n",
		rcfile["fish"]: `if status --is-login
        and test -f ~/.profile
        and not set -q FISH_SOURCED_PROFILE
    FISH=(status fish-path) exec bash --login -c "FISH_SOURCED_PROFILE=true exec $FISH --login"
end
`}))
}

func TestFishExecedAgain(t *testing.T) {
	h := startExecedAgain(t)
	h.check(
		step{cmd: `echo $FROM_PROFILE; set -q XDG_DATA_DIRS; or echo unset`, stdout: "yes\r\nunset\r\n"},
		// Commands start with the modes fish gives them, not its line editor's.
		step{cmd: canonical, stdout: "on\r\n"},
		step{cmd: "stty -a | string match -q '* echo *'"},
		step{cmd: "stty raw; echo $status", stdout: "0\n"},
		step{cmd: canonical, stdout: "on\r\n"},
	)
}

// A config's vi mode, or prompt, changes nothing.
func TestFishViMode(t *testing.T) {
	h := startFish(t, `fish_vi_key_bindings
function fish_prompt; echo 'my prompt> '; end
`)
	h.alive()
	h.alive()
}

// fish_preexec and fish_postexec fire once for each command, with it, and
// commands go into history, unless they start with a space.
func TestFishEventsAndHistory(t *testing.T) {
	h := startFish(t, `
function pre --on-event fish_preexec; echo "pre $argv" >> ~/log; end
function post --on-event fish_postexec; echo "post $argv $status" >> ~/log; end
`)
	h.run("echo one")
	h.run(" echo hidden")
	h.run("false")
	h.run("echo (")
	h.run("echo two\necho three")
	want := "pre echo one\npost echo one 0\npre  echo hidden\npost  echo hidden 0\npre false\npost false 1\n" +
		"pre echo two\necho three\npost echo two\necho three 0\n"
	if log := h.read("log"); log != want {
		t.Errorf("events:\n%s\nwant:\n%s", log, want)
	}
	h.history("echo one", "false", "echo two\necho three")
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

// Commands get the terminal, as programs that read passwords (sudo) or
// draw progress (scp) check: at the start, after a cancel, and loaded late.
func TestFishForeground(t *testing.T) {
	foreground := step{
		cmd:    `sh -c 'test $(ps -o pgid= -p $$) = $(ps -o tpgid= -p $$) && echo fg || echo bg'`,
		stdout: "fg\r\n",
	}
	h := start(t, "fish")
	h.check(foreground)
	id := h.begin("while true; end")
	time.Sleep(300 * time.Millisecond)
	h.s.Interrupt(id)
	h.exit(id)
	h.check(foreground)

	startExecedAgain(t).check(foreground)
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
