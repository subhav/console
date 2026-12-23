package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func startZsh(t *testing.T) *harness {
	t.Helper()
	return startZshIn(t, t.TempDir(), "")
}

// startZshIn starts a zsh session with home as $HOME and rc as its .zshrc.
func startZshIn(t *testing.T, home, rc string) *harness {
	t.Helper()
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("no zsh")
	}
	if err := os.WriteFile(home+"/.zshrc", []byte(rc), 0o644); err != nil {
		t.Fatal(err)
	}
	return startWith(t, Options{Shell: "zsh", Dir: home})
}

func TestZshRun(t *testing.T) {
	h := startZsh(t)
	e := h.run(1, "echo out; echo err >&2; false")
	if e.Code != 1 || h.text(1) != "out\r\n" || h.out[1]["stderr"] != "err\n" {
		t.Errorf("%+v %q", e, h.out[1])
	}
	if got := h.text(0); got != "" {
		t.Errorf("output outside commands %q", got)
	}
}

// What a command leaves for the next, as at a prompt, however it ends.
func TestZshCarriesOver(t *testing.T) {
	h := startZsh(t)
	for i, c := range []struct {
		cmd, want string
		code      int
	}{
		{"(exit 3)", "", 3},
		{"# nothing to run", "", 3},
		{"echo $?", "3\r\n", 0},
		{"typeset foo=1; bar=2; hi() { echo hi }; alias yo='echo yo'; cd /", "", 0},
		{"echo $foo $bar $(hi) $PWD", "1 2 hi /\r\n", 0},
		{"yo\necho two", "yo\r\ntwo\r\n", 0},
		{"return 4", "", 4},
		{"echo $?", "4\r\n", 0},
		{"echo no; (", "", 1},
		{"echo ${nope?gone}; echo no", "", 1},
		{"break", "", 1},
		{`echo 'a!!b' "$(printf 'é\t\\')"`, "a!!b é\t\\\r\n", 0},
		{"setopt sh_word_split no_nomatch xtrace; unsetopt xtrace", "", 0},
		{"x='a b'; print -l $x", "a\r\nb\r\n", 0},
	} {
		if e := h.run(i+1, c.cmd); h.text(i+1) != c.want || e.Code != c.code {
			t.Errorf("%q: %d %q, want %d %q", c.cmd, e.Code, h.text(i+1), c.code, c.want)
		}
	}
	// Go's pipes aren't the command's.
	if h.run(30, "ls -d /dev/fd/{3..20} 2>/dev/null"); h.text(30) != "" {
		t.Errorf("descriptors: %q", h.text(30))
	}
}

func TestZshInterrupt(t *testing.T) {
	h := startZsh(t)
	for i, cmd := range []string{
		"sleep 5; echo after",
		"while :; do :; done; echo after", // zsh itself gets SIGINT
		"read x; echo after",
		"for i in 1 2; do sleep 5; done; echo after",
	} {
		id := 10 * (i + 1)
		h.s.Run(id, cmd)
		time.Sleep(200 * time.Millisecond)
		h.s.Interrupt(id)
		e := h.until(func(e Event) bool { return e.Kind == Exit && e.ID == id })
		if e.Code != 130 || strings.Contains(h.text(id), "after") {
			t.Errorf("%q: %+v %q", cmd, e, h.out[id])
		}
		if h.run(id+1, "echo $?"); h.text(id+1) != "130\r\n" {
			t.Errorf("after %q: %q", cmd, h.out[id+1])
		}
	}
}

func TestZshStop(t *testing.T) {
	h := startZsh(t)
	h.s.Run(1, "while true; do sleep 1; done")
	h.until(func(e Event) bool { return e.Kind == Job && e.ID == 1 && e.Name == "sleep" })
	h.s.Stop(1)
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	h.run(2, "echo alive")
}

func TestZshPasswordMode(t *testing.T) {
	h := startZsh(t)
	h.s.Run(1, `read -s "pw?pw: "; echo "got $pw"`)
	h.until(func(e Event) bool { return e.Kind == Mode && !e.Echo })
	h.s.Input(1, "secret\r")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.text(1); !strings.Contains(got, "got secret") {
		t.Errorf("output %q", got)
	}
}

func TestZshExit(t *testing.T) {
	h := startZsh(t)
	h.s.Run(1, "exit 3")
	if e := h.until(func(e Event) bool { return e.Kind == Closed }); e.Code != 3 {
		t.Errorf("code %d", e.Code)
	}
}

func TestZshEOF(t *testing.T) { testEOF(t, startZsh(t)) }

func TestZshMove(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testMove(t, startZshIn(t, home, ""), home)
}

// The startup files run, with the terminal, and the user's hooks run as at
// a prompt, with the user's options, around commands alone.
func TestZshStartupAndHooks(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(home+"/.zprofile", []byte("export PROFILE=1\n"), 0o644)
	h := startZshIn(t, home, `
[[ -t 0 && -t 1 && -o interactive && -o login ]] && RC=$PROFILE
setopt extended_glob
alias -g print=broken printf=broken
precmd() { echo "precmd $?" >>~/log }
post() { local s=$?; [[ aab == a#b ]] && echo "post $s" >>~/log }
pre() { echo "pre $1" >>~/log }
precmd_functions+=(post) preexec_functions+=(pre)
`)
	if h.run(1, "echo $RC; false"); h.text(1) != "1\r\n" {
		t.Errorf("startup files: %q", h.text(1))
	}
	h.s.History()
	h.until(func(e Event) bool { return e.Kind == History })
	h.s.Complete(1, 0, "ech")
	h.until(func(e Event) bool { return e.Kind == Completions })
	h.run(2, "precmd_functions=()")
	log, _ := os.ReadFile(home + "/log")
	want := "precmd 0\npost 0\n" + // before the first prompt
		"pre echo $RC; false\nprecmd 1\npost 1\n" +
		"pre precmd_functions=()\nprecmd 0\n"
	if string(log) != want {
		t.Errorf("hooks:\n%s\nwant:\n%s", log, want)
	}
}

func TestZshHistory(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(home+"/.zsh_history", []byte("before\n"), 0o600)
	h := startZshIn(t, home, "HISTFILE=~/.zsh_history HISTSIZE=100 SAVEHIST=100\nsetopt hist_ignore_space\n")
	h.run(1, "echo one")
	h.run(2, " echo hidden")
	h.run(3, "echo two\necho three")
	h.s.History()
	e := h.until(func(e Event) bool { return e.Kind == History })
	if want := []string{"before", "echo one", "echo two\necho three"}; !slices.Equal(e.Entries, want) {
		t.Errorf("history %q, want %q", e.Entries, want)
	}
	// As each command runs, not only as zsh exits.
	b, _ := os.ReadFile(home + "/.zsh_history")
	if want := "before\necho one\necho two\\\necho three\n"; string(b) != want {
		t.Errorf("saved %q, want %q", b, want)
	}
}

func TestZshComplete(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(home+"/my dir/sub", 0o755)
	os.WriteFile(home+"/my file", nil, 0o644)
	os.WriteFile(home+"/a=b", nil, 0o644)
	h := startZshIn(t, home, `
_greet() { _describe greeting '(hello:a\ greeting bye:a\ farewell)' }
autoload -Uz compinit; compinit -D -u; compdef _greet greet
`)
	n := 0
	complete := func(line string) (string, map[string]Completion) {
		t.Helper()
		n++
		if err := h.s.Complete(n, 0, line); err != nil {
			t.Fatal(err)
		}
		e := h.until(func(e Event) bool { return e.Kind == Completions && e.Req == n })
		got := map[string]Completion{}
		for _, c := range e.Items {
			got[c.Label] = c
		}
		return e.Word, got
	}
	for _, c := range []struct {
		line, word string
		want       Completion
	}{
		{"ls my", "my", Completion{Label: "my dir/", Insert: `my\ dir/`, NoSpace: true}},
		{"ls my", "my", Completion{Label: "my file", Insert: `my\ file`}},
		{"ls 'my f", "'my f", Completion{Label: "my file", Insert: "'my file'"}},
		{`ls my\ dir/`, `my\ dir/`, Completion{Label: "sub/", Insert: `my\ dir/sub/`, NoSpace: true}},
		{`ls "my dir/`, `"my dir/`, Completion{Label: "sub/", Insert: `"my dir/sub/`, NoSpace: true}},
		{"ls ~/my", "~/my", Completion{Label: "my file", Insert: `~/my\ file`}},
		{"ls $HOME/a", "$HOME/a", Completion{Label: "a=b", Insert: "$HOME/a=b"}},
		{"echo x; ls a", "a", Completion{Label: "a=b", Insert: "a=b"}},
		{"echo $HOM", "$HOM", Completion{Label: "$HOME", Insert: "$HOME"}},
		{"greet ", "", Completion{Label: "hello", Insert: "hello", Detail: "a greeting"}},
		{"compin", "compin", Completion{Label: "compinit", Insert: "compinit"}},
	} {
		word, got := complete(c.line)
		if word != c.word || got[c.want.Label] != c.want {
			t.Errorf("%q: word %q, %+v, want %+v", c.line, word, got, c.want)
		}
	}
	if h.run(50, "echo ok"); h.text(50) != "ok\r\n" || h.text(0) != "" {
		t.Errorf("after completing: %v", h.out)
	}
}

// With no startup files, zsh doesn't ask the user to make some, and
// completes all the same.
func TestZshBare(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("no zsh")
	}
	home := t.TempDir()
	h := startWith(t, Options{Shell: "zsh", Dir: home})
	os.WriteFile(home+"/file", nil, 0o644)
	h.s.Complete(1, 0, "ls f")
	e := h.until(func(e Event) bool { return e.Kind == Completions })
	if len(e.Items) != 1 || e.Items[0].Insert != "file" {
		t.Errorf("%+v", e.Items)
	}
	// Nor does it leave files behind.
	if fs, _ := os.ReadDir(home); len(fs) != 1 {
		t.Errorf("files: %v", fs)
	}
}

func TestZshUnread(t *testing.T) { testUnread(t, startZsh(t)) }

func TestZshSuspend(t *testing.T) { testSuspend(t, startZsh(t)) }

func TestZshTraceAndUnset(t *testing.T) {
	h := startZsh(t)
	for i, c := range []struct{ cmd, stdout, stderr string }{
		{"mkdir -p some/dir", "", ""},
		{"echo $_", "some/dir\r\n", ""},
		{"set -x", "", ""},
		{"echo traced", "traced\r\n", "+(eval):1> echo traced\n"},
		{"set +x", "", "+(eval):1> set +x\n"},
		{"echo quiet", "quiet\r\n", ""},
		{"set -u; echo $nope", "", "(eval):1: nope: parameter not set\n"},
		{"echo fine", "fine\r\n", ""},
	} {
		h.run(i+1, c.cmd)
		if out := h.out[i+1]; out["stdout"] != c.stdout || out["stderr"] != c.stderr {
			t.Errorf("%q: stdout %q stderr %q", c.cmd, out["stdout"], out["stderr"])
		}
	}
}

func TestZshGoTo(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testGoTo(t, startZshIn(t, home, ""), home)
}

func TestZshVariables(t *testing.T) {
	home := t.TempDir()
	testVariables(t, startZshIn(t, home, "mine=1\n"), []string{"x='a\nb'; export Y=2; arr=(1 'two three'); typeset -A m; m[k]='v w'"},
		map[string]string{"x": "a\nb", "Y": "x 2", "arr": "(1 'two three')", "m": "(k 'v w')", "HOME": "x " + home, "mine": "", "IFS": ""})
}
