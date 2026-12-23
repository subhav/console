package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// escapes matches terminal escape sequences, which fish writes around
// commands: color resets, character sets, OSC 133 marks.
var escapes = regexp.MustCompile(`\x1b(\[[0-9;?]*[a-zA-Z]|\][^\x07\x1b]*(\x07|\x1b\\)|[ -/][0-~])`)

// text is a command's stdout without escape sequences.
func (h *harness) text(id int) string {
	return escapes.ReplaceAllString(h.out[id]["stdout"], "")
}

// startFish starts a fish session, $FISH or fish on $PATH, in a new home.
func startFish(t *testing.T) *harness {
	t.Helper()
	return startFishIn(t, t.TempDir())
}

func startFishIn(t *testing.T, home string) *harness {
	t.Helper()
	fish := os.Getenv("FISH")
	if fish == "" {
		fish = "fish"
	}
	if _, err := exec.LookPath(fish); err != nil {
		t.Skip("no fish")
	}
	return startWith(t, Options{Shell: fish, Dir: home})
}

func TestFishRun(t *testing.T) {
	h := startFish(t)
	e := h.run(1, "echo out; echo err >&2; false")
	if e.Code != 1 {
		t.Errorf("exit code %d, want 1", e.Code)
	}
	if got := h.text(1); got != "out\r\n" {
		t.Errorf("stdout %q", got)
	}
	if got := h.out[1]["stderr"]; got != "err\n" {
		t.Errorf("stderr %q", got)
	}
	// What fish's line editor draws isn't output.
	if got := h.text(0); got != "" {
		t.Errorf("output outside commands %q", got)
	}
}

func TestFishStatePersists(t *testing.T) {
	h := startFish(t)
	h.run(1, "set x hello; mkdir sub; cd sub")
	e := h.run(2, "echo $x $status")
	if got := h.text(2); got != "hello 0\r\n" {
		t.Errorf("stdout %q", got)
	}
	if !strings.HasSuffix(e.Dir, "/sub") {
		t.Errorf("dir %q", e.Dir)
	}
	h.run(3, "for i in 1 2\n  echo line $i\nend")
	if got := h.text(3); got != "line 1\r\nline 2\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestFishMalformed(t *testing.T) {
	h := startFish(t)
	for id, cmd := range map[int]string{1: "echo (", 2: "echo 'open", 3: "nosuchcommand", 8: "for f in a b", 9: "echo )"} {
		e := h.run(id, cmd)
		if e.Code == 0 {
			t.Errorf("%q: code 0", cmd)
		}
		if h.out[id]["stderr"] == "" {
			t.Errorf("%q: no error", cmd)
		}
	}
	for id, cmd := range map[int]string{4: "", 5: "  ", 6: "# a comment"} {
		h.run(id, cmd)
	}
	if e := h.run(7, "echo ok"); e.Code != 0 || h.text(7) != "ok\r\n" {
		t.Errorf("after: %+v %q", e, h.out[7])
	}
}

func TestFishInterrupt(t *testing.T) {
	h := startFish(t)
	if err := h.s.Run(1, "sleep 5; echo after"); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Job && e.ID == 1 && e.Name == "sleep" })
	h.s.Interrupt(1)
	e := h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if e.Code == 0 || strings.Contains(h.text(1), "after") {
		t.Errorf("code %d, output %q", e.Code, h.out[1])
	}
	if e := h.run(2, "echo alive"); h.text(2) != "alive\r\n" {
		t.Errorf("after interrupt: %+v %q", e, h.out[2])
	}
}

func TestFishInputAndPasswordMode(t *testing.T) {
	h := startFish(t)
	if err := h.s.Run(1, `read -s -P "pw: " pw; echo "got $pw"`); err != nil {
		t.Fatal(err)
	}
	// fish's read is its own line editor, with the terminal in raw mode.
	h.until(func(e Event) bool { return e.Kind == Mode && !e.Canonical })
	time.Sleep(100 * time.Millisecond)
	h.s.Input(1, "secret\r")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.text(1); !strings.Contains(got, "got secret") {
		t.Errorf("output %q", got)
	}
}

// A program's password prompt, as sudo's: the terminal is the program's,
// so it's seen as one, with echo off and lines on.
func TestFishProgramPasswordMode(t *testing.T) {
	h := startFish(t)
	if err := h.s.Run(1, `sh -c 'stty -echo; read pw; stty echo; echo "got $pw"'`); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Mode && !e.Echo && e.Canonical })
	h.s.Input(1, "secret\r")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.text(1); !strings.Contains(got, "got secret") {
		t.Errorf("output %q", got)
	}
}

func TestFishHistory(t *testing.T) {
	h := startFish(t)
	h.run(1, "echo one")
	h.run(2, "echo two\necho three")
	if err := h.s.History(); err != nil {
		t.Fatal(err)
	}
	e := h.until(func(e Event) bool { return e.Kind == History })
	if want := []string{"echo one", "echo two\necho three"}; !slices.Equal(e.Entries, want) {
		t.Errorf("history %q, want %q", e.Entries, want)
	}
}

func TestFishComplete(t *testing.T) {
	home := t.TempDir()
	os.Mkdir(home+"/my dir", 0o755)
	os.WriteFile(home+"/my file", nil, 0o644)
	h := startFishIn(t, home)
	complete := func(id int, line string) Event {
		t.Helper()
		if err := h.s.Complete(id, 0, line); err != nil {
			t.Fatal(err)
		}
		return h.until(func(e Event) bool { return e.Kind == Completions && e.Req == id })
	}

	e := complete(1, "ls my")
	got := map[string]Completion{}
	for _, c := range e.Items {
		got[c.Label] = c
	}
	if e.Word != "my" || got["my dir/"].Insert != `my\ dir/` || !got["my dir/"].NoSpace || got["my file"].Insert != `my\ file` {
		t.Errorf("word %q, items %+v", e.Word, e.Items)
	}

	e = complete(2, "ls 'my f")
	if len(e.Items) != 1 || e.Word != "'my f" || e.Items[0].Insert != "'my file" {
		t.Errorf("quoted: word %q, items %+v", e.Word, e.Items)
	}

	// Commands come with fish's descriptions.
	e = complete(3, "string spl")
	if len(e.Items) == 0 || e.Items[0].Label != "split" && e.Items[0].Label != "split0" {
		t.Errorf("string: %+v", e.Items)
	}
	e = complete(4, "ls --colo")
	if len(e.Items) == 0 || e.Items[0].Detail == "" {
		t.Errorf("descriptions: %+v", e.Items)
	}

	// Completion leaves the command line empty: the next command runs as is.
	if h.run(5, "echo ok"); h.text(5) != "ok\r\n" {
		t.Errorf("after completing: %q", h.out[5])
	}
}

func TestFishStop(t *testing.T) {
	h := startFish(t)
	if err := h.s.Run(1, "while true; sleep 1; end"); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Job && e.ID == 1 && e.Name == "sleep" })
	h.s.Stop(1)
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	h.run(2, "echo alive")
}

func TestFishExit(t *testing.T) {
	h := startFish(t)
	h.s.Run(1, "exit 3")
	e := h.until(func(e Event) bool { return e.Kind == Closed })
	if e.Code != 3 {
		t.Errorf("code %d", e.Code)
	}
}

func TestFishSuggest(t *testing.T) {
	home := t.TempDir()
	os.Mkdir(home+"/somewhere", 0o755)
	os.WriteFile(home+"/notes.txt", nil, 0o644)
	h := startFishIn(t, home)
	suggest := func(id int, line string) string {
		t.Helper()
		if err := h.s.Suggest(id, line); err != nil {
			t.Fatal(err)
		}
		return h.until(func(e Event) bool { return e.Kind == Suggestion && e.Req == id }).Data
	}
	h.run(1, "echo first one")
	h.run(2, "echo second one")
	h.run(3, "nosuchprogram --flag")
	h.run(4, "cd somewhere")
	h.run(5, "cd ..")
	os.Remove(home + "/somewhere")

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
		if got := suggest(10, line); got != want {
			t.Errorf("%q: suggested %q, want %q", line, got, want)
		}
	}
	// Suggesting leaves the command line empty: the next command runs as is.
	if h.run(20, "echo ok"); h.text(20) != "ok\r\n" {
		t.Errorf("after suggesting: %q", h.out[20])
	}
}

// Typing runs nothing, though completing with Tab may: git's completions run
// git, which runs what the repo's config says to.
func TestFishSuggestRunsNothing(t *testing.T) {
	home := t.TempDir()
	h := startFishIn(t, home)
	h.run(1, `complete -c probe -f -a '(touch ran; echo word)'`)
	h.run(2, `complete -c probe -n 'touch ran' -a other`)
	h.run(3, `git init -q; echo '#!/bin/sh'\n'touch ran' >hook; chmod +x hook; git config core.fsmonitor ./hook`)
	for i, line := range []string{"probe ", "probe w", "echo; probe ", "echo (probe ", "git add ", "git checkout ", "ls (touch ran)/"} {
		if err := h.s.Suggest(10+i, line); err != nil {
			t.Fatal(err)
		}
		h.until(func(e Event) bool { return e.Kind == Suggestion && e.Req == 10+i })
		if os.Remove(home+"/ran") == nil {
			t.Errorf("typing %q ran something", line)
		}
	}
}

// Back in its loop after an interruption, fish served from its line
// editor, which leaves its own raw modes: the next command starts with the
// usual ones all the same, as a password prompt (sudo's) keeps them.
func TestFishModesAfterInterrupt(t *testing.T) {
	const canonical = `stty -a | string match -q -r -- '(^| )icanon( |$)' && echo on || echo off`
	h := startFish(t)
	h.run(1, `complete -c spin -f -a '(while true; end)'`)
	if err := h.s.Complete(2, 0, "spin "); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if h.run(3, canonical); h.text(3) != "on\r\n" {
		t.Errorf("after an interrupted completion: %q", h.text(3))
	}
	h.s.Run(4, "while true; end")
	time.Sleep(300 * time.Millisecond)
	h.s.Interrupt(4)
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 4 })
	if h.run(5, canonical); h.text(5) != "on\r\n" {
		t.Errorf("after a cancel: %q", h.text(5))
	}
}

func TestFishModesReset(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(home+"/.config/fish", 0o755)
	os.WriteFile(home+"/.config/fish/config.fish", []byte("stty -echoctl\n"), 0o644)
	h := startFishIn(t, home)
	testModesReset(t, h)
	// $status is the command's, not the hidden command's.
	h.run(40, "false")
	if h.run(41, "echo $status"); h.text(41) != "1\r\n" {
		t.Errorf("$status after false: %q", h.text(41))
	}
	// The hidden command that resets them stays out of history.
	if err := h.s.History(); err != nil {
		t.Fatal(err)
	}
	e := h.until(func(e Event) bool { return e.Kind == History })
	for _, entry := range e.Entries {
		if strings.Contains(entry, "__rc") {
			t.Errorf("history has %q", entry)
		}
	}
}

func TestFishEchoIsStdin(t *testing.T) {
	h := startFish(t)
	if err := h.s.Run(1, "head -n1"); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Job && e.ID == 1 && e.Name == "head" })
	h.s.Input(1, "bob\n")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.out[1]["stdin"]; got != "bob\r\n" {
		t.Errorf("stdin %q", got)
	}
	if got := h.text(1); got != "bob\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestFishStuckStarting(t *testing.T) {
	old := StartTimeout
	StartTimeout = 500 * time.Millisecond
	t.Cleanup(func() { StartTimeout = old })
	home := t.TempDir()
	os.MkdirAll(home+"/.config/fish", 0o755)
	os.WriteFile(home+"/.config/fish/config.fish", []byte("echo 'Pick a theme:'\nread choice\n"), 0o644)
	h := startStuck(t, home)
	e := h.until(func(e Event) bool { return e.Kind == Stuck || e.Kind == Ready })
	if e.Kind != Stuck || !strings.Contains(e.Data, "Pick a theme:") {
		t.Errorf("%+v", e)
	}
}

func TestFishStuckSaysErrors(t *testing.T) {
	old := StartTimeout
	StartTimeout = 500 * time.Millisecond
	t.Cleanup(func() { StartTimeout = old })
	home := t.TempDir()
	os.MkdirAll(home+"/.config/fish", 0o755)
	os.WriteFile(home+"/.config/fish/config.fish", []byte("echo oops >&2\nread choice\n"), 0o644)
	h := startStuck(t, home)
	if e := h.until(func(e Event) bool { return e.Kind == Stuck }); !strings.Contains(e.Data, "oops") {
		t.Errorf("%q", e.Data)
	}
}

// startStuck starts fish in home without waiting for it to be ready.
func startStuck(t *testing.T, home string) *harness {
	t.Helper()
	fish := os.Getenv("FISH")
	if fish == "" {
		fish = "fish"
	}
	if _, err := exec.LookPath(fish); err != nil {
		t.Skip("no fish")
	}
	s, err := Start(Options{Shell: fish, Dir: home, Env: []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return &harness{t: t, s: s, out: map[int]map[string]string{}}
}

// A config that has bash load ~/.profile and exec fish again, which then
// hasn't got the init command, as some do.
func TestFishExecedAgain(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(home+"/.config/fish", 0o755)
	os.WriteFile(home+"/.profile", []byte("export FROM_PROFILE=yes\n"), 0o644)
	os.WriteFile(home+"/.config/fish/config.fish", []byte(`if status --is-login
        and test -f ~/.profile
        and not set -q FISH_SOURCED_PROFILE
    FISH=(status fish-path) exec bash --login -c "FISH_SOURCED_PROFILE=true exec $FISH --login"
end
`), 0o644)
	h := startFishIn(t, home)
	if e := h.run(1, `echo $FROM_PROFILE; set -q XDG_DATA_DIRS; or echo unset`); e.Code != 0 || h.text(1) != "yes\r\nunset\r\n" {
		t.Errorf("%+v %q", e, h.out[1])
	}
	// Commands start with the modes fish gives them, not its line editor's.
	if e := h.run(2, "stty -a"); !strings.Contains(h.text(2), " icanon") || !strings.Contains(h.text(2), " echo ") {
		t.Errorf("%+v %q", e, h.text(2))
	}
	if e := h.run(3, "stty raw; echo $status"); e.Code != 0 {
		t.Errorf("%+v", e)
	}
	if h.run(4, "stty -a"); !strings.Contains(h.text(4), " icanon") {
		t.Errorf("modes not reset: %q", h.text(4))
	}
}

// A config's vi mode, or prompt, changes nothing.
func TestFishViMode(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(home+"/.config/fish", 0o755)
	os.WriteFile(home+"/.config/fish/config.fish", []byte(`fish_vi_key_bindings
function fish_prompt; echo 'my prompt> '; end
`), 0o644)
	h := startFishIn(t, home)
	for id := 1; id <= 2; id++ {
		if e := h.run(id, "echo ok"); e.Code != 0 || h.text(id) != "ok\r\n" {
			t.Errorf("%+v %q", e, h.out[id])
		}
	}
}

// Suggestions asked for at each key typed don't pile up: those overtaken
// by the next are answered empty at once, and the last is worked out.
func TestFishSuggestionsDontQueue(t *testing.T) {
	h := startFishIn(t, t.TempDir())
	h.run(1, "echo nosuchcommand-was-here")
	line := "echo nosuchcommand"
	for i := 1; i <= len(line); i++ {
		if err := h.s.Suggest(100+i, line[:i]); err != nil {
			t.Fatal(err)
		}
	}
	answered := map[int]string{}
	for len(answered) < len(line) {
		e := h.until(func(e Event) bool { return e.Kind == Suggestion })
		answered[e.Req] = e.Data
	}
	if got := answered[100+len(line)]; got != "echo nosuchcommand-was-here" {
		t.Errorf("the last: %q", got)
	}
	// At most the first and last went to fish.
	worked := 0
	for id, data := range answered {
		if data != "" && id != 100+len(line) {
			worked++
		}
	}
	if worked > 1 {
		t.Errorf("%d overtaken suggestions were worked out: %v", worked, answered)
	}
	if h.run(2, "echo ok"); h.text(2) != "ok\r\n" {
		t.Errorf("after: %q", h.out[2])
	}
}

// What a command leaves for the next, as at a prompt.
func TestFishCarriesOver(t *testing.T) {
	h := startFish(t)
	for i, c := range []struct{ cmd, want string }{
		{"false | true", ""},
		{"echo $pipestatus $status", "1 0 0\r\n"},
		{"false", ""},
		{"echo $status", "1\r\n"},
		{"set foo 1; set -g bar 2; function hi; echo hi; end; cd /", ""},
		{"echo $foo $bar (hi) $PWD", "1 2 hi /\r\n"},
		{"sleep 0.3", ""},
		{"test $CMD_DURATION -ge 250; and echo long", "long\r\n"},
		{"echo $argv", "\r\n"},
	} {
		if h.run(i+1, c.cmd); h.text(i+1) != c.want {
			t.Errorf("%q: %q, want %q", c.cmd, h.text(i+1), c.want)
		}
	}
	// Go's pipes aren't the command's.
	if h.run(20, "command ls -d /dev/fd/{4,5,6,7,8,9,10,11,12} 2>/dev/null"); h.text(20) != "" {
		t.Errorf("descriptors: %q", h.text(20))
	}
}

// fish_preexec and fish_postexec fire once for each command, with it, and
// commands go into history, unless they start with a space.
func TestFishEventsAndHistory(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(home+"/.config/fish", 0o755)
	os.WriteFile(home+"/.config/fish/config.fish", []byte(`
function pre --on-event fish_preexec; echo "pre $argv" >> ~/log; end
function post --on-event fish_postexec; echo "post $argv $status" >> ~/log; end
`), 0o644)
	h := startFishIn(t, home)
	h.run(1, "echo one")
	h.run(2, " echo hidden")
	h.run(3, "false")
	h.run(4, "echo (")
	log, _ := os.ReadFile(home + "/log")
	if want := "pre echo one\npost echo one 0\npre  echo hidden\npost  echo hidden 0\npre false\npost false 1\n"; string(log) != want {
		t.Errorf("events:\n%s\nwant:\n%s", log, want)
	}
	h.s.History()
	e := h.until(func(e Event) bool { return e.Kind == History })
	if want := []string{"echo one", "false"}; !slices.Equal(e.Entries, want) {
		t.Errorf("history %q, want %q", e.Entries, want)
	}
}

// Ctrl-C while fish itself runs something cancels fish's request loop too,
// which serves again from the line editor's prompt (see server.fish), as
// many times as it takes.
func TestFishInterruptInFish(t *testing.T) {
	h := startFish(t)
	for i, cmd := range []string{"while true; end", "function f; while true; end; end; f; echo after", "while true; end"} {
		id := 2*i + 1
		if err := h.s.Run(id, cmd); err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond)
		h.s.Interrupt(id)
		e := h.until(func(e Event) bool { return e.Kind == Exit && e.ID == id })
		if e.Code == 0 || strings.Contains(h.text(id), "after") {
			t.Errorf("%q: %+v %q", cmd, e, h.out[id])
		}
		if h.run(id+1, "echo alive"); h.text(id+1) != "alive\r\n" {
			t.Errorf("after %q: %q", cmd, h.out[id+1])
		}
	}
}

// A command run while fish works out a completion or suggestion doesn't
// wait for it: fish drops it, answering nothing.
func TestFishRunInterruptsCompletion(t *testing.T) {
	h := startFish(t)
	h.run(1, `function __slow; while true; end; end
complete -c spin -f -a '(__slow)'
complete -c nap -f -a '(sleep 30; echo late)'`)
	for i, line := range []string{"spin ", "nap "} {
		id := 10 * (i + 1)
		if err := h.s.Complete(id, 0, line); err != nil {
			t.Fatal(err)
		}
		if err := h.s.Suggest(id+1, line); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		start := time.Now()
		if e := h.run(id+2, "echo ran"); e.Code != 0 || h.text(id+2) != "ran\r\n" {
			t.Errorf("%q: %+v %q", line, e, h.out[id+2])
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("%q: waited %v", line, d)
		}
		answers := 0
		for _, e := range h.log {
			if e.Kind == Completions && e.Req == id || e.Kind == Suggestion && e.Req == id+1 {
				answers++
				if len(e.Items) != 0 || e.Data != "" {
					t.Errorf("%q: answered %+v", line, e)
				}
			}
		}
		if answers != 2 {
			t.Errorf("%q: %d answers", line, answers)
		}
	}
	// Completion still works.
	if err := h.s.Complete(30, 0, "string spl"); err != nil {
		t.Fatal(err)
	}
	if e := h.until(func(e Event) bool { return e.Kind == Completions && e.Req == 30 }); len(e.Items) == 0 {
		t.Errorf("after: %+v", e)
	}
}

func TestFishMove(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testMove(t, startFishIn(t, home), home)
}

func TestFishEOF(t *testing.T) {
	testEOF(t, startFish(t))
}

// Commands get the terminal, as programs that read passwords (sudo) or
// draw progress (scp) check: at the start, after a cancel, and loaded late.
func TestFishForeground(t *testing.T) {
	const check = `sh -c 'test "$(ps -o pgid= -p $$)" = "$(ps -o tpgid= -p $$)" && echo fg || echo bg'`
	fg := func(t *testing.T, h *harness, id int) {
		t.Helper()
		if h.run(id, check); h.text(id) != "fg\r\n" {
			t.Errorf("%d: %q", id, h.text(id))
		}
	}
	t.Run("start", func(t *testing.T) {
		h := startFish(t)
		fg(t, h, 1)
		h.s.Run(2, "while true; end")
		time.Sleep(300 * time.Millisecond)
		h.s.Interrupt(2)
		h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 2 })
		fg(t, h, 3)
	})
	t.Run("late", func(t *testing.T) {
		home := t.TempDir()
		os.MkdirAll(home+"/.config/fish", 0o755)
		os.WriteFile(home+"/.profile", nil, 0o644)
		// As TestFishExecedAgain's.
		os.WriteFile(home+"/.config/fish/config.fish", []byte(`if status --is-login
        and test -f ~/.profile
        and not set -q FISH_SOURCED_PROFILE
    FISH=(status fish-path) exec bash --login -c "FISH_SOURCED_PROFILE=true exec $FISH --login"
end
`), 0o644)
		h := startFishIn(t, home)
		fg(t, h, 1)
	})
}

func TestFishUnread(t *testing.T) {
	h := startFish(t)
	if err := h.s.Run(1, "echo up; sleep 0.5"); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Output && e.ID == 1 })
	if err := h.s.Input(1, "ls\n"); err != nil {
		t.Fatal(err)
	}
	if e := h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 }); e.Data != "ls\n" {
		t.Errorf("unread %q", e.Data)
	}
}

// A suspended command says so, as at fish's prompt; again after fg; and what
// runs after it doesn't.
func TestFishSuspend(t *testing.T) {
	h := startFish(t)
	for i, cmd := range []string{"cat", "fg"} {
		if err := h.s.Run(i+1, cmd); err != nil {
			t.Fatal(err)
		}
		h.until(func(e Event) bool { return e.Kind == Job && e.ID == i+1 && e.Name == "cat" })
		if err := h.s.Suspend(i + 1); err != nil {
			t.Fatal(err)
		}
		h.until(func(e Event) bool { return e.Kind == Exit && e.ID == i+1 })
		if got := h.out[i+1]["stderr"]; !strings.Contains(got, "fish: Job 1, 'cat' has stopped\n") {
			t.Errorf("%s, suspended: stderr %q", cmd, got)
		}
	}
	if h.run(3, "true"); len(h.out[3]) != 0 {
		t.Errorf("after: %q", h.out[3])
	}
}

func TestFishGoTo(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testGoTo(t, startFishIn(t, home), home)
}

func TestFishVariables(t *testing.T) {
	home := t.TempDir()
	testVariables(t, startFishIn(t, home), []string{"set x 'a b' c; set -x Y 2"},
		map[string]string{"x": "a b c", "Y": "x 2", "HOME": "x " + home, "fish_greeting": ""})
}
