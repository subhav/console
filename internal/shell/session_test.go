package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRunSeparatesStreams(t *testing.T) {
	h := start(t)
	e := h.run(1, "echo out; echo err >&2; false")
	if e.Code != 1 {
		t.Errorf("exit code %d, want 1", e.Code)
	}
	if got := h.out[1]["stdout"]; got != "out\r\n" {
		t.Errorf("stdout %q", got)
	}
	if got := h.out[1]["stderr"]; got != "err\n" {
		t.Errorf("stderr %q", got)
	}
}

func TestStatePersists(t *testing.T) {
	h := start(t)
	h.run(1, "x=hello; mkdir sub; cd sub")
	e := h.run(2, `echo "$x" $?`)
	if got := h.out[2]["stdout"]; got != "hello 0\r\n" {
		t.Errorf("stdout %q", got)
	}
	if !strings.HasSuffix(e.Dir, "/sub") {
		t.Errorf("dir %q", e.Dir)
	}
}

func TestStdinAndStdoutAreTerminal(t *testing.T) {
	h := start(t)
	h.run(1, `[ -t 0 ] && [ -t 1 ] && [ ! -t 2 ] && echo yes; echo hi > /dev/tty`)
	if got := h.out[1]["stdout"]; got != "yes\r\nhi\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestInputAndPasswordMode(t *testing.T) {
	h := start(t)
	h.begin(1, `read -s -p "pw: " pw; echo; echo "got $pw"`)
	until(h, func(e Mode) bool { return !e.Echo && e.Canonical })
	h.s.Input(1, "secret\n")
	h.exit(1)
	got := h.out[1]["stdout"] + h.out[1]["stderr"]
	if !strings.Contains(got, "got secret") || strings.Contains(got, "pw: secret") {
		t.Errorf("output %q", got)
	}
}

func TestInterrupt(t *testing.T) {
	for _, cmd := range []string{
		"for i in 1 2 3; do echo $i; sleep 5; done; echo after", // job in a loop
		"while :; do :; done; echo after",                       // builtins only: bash itself gets SIGINT
		"f() { sleep 5; echo after; }; f; echo after",           // job in a function
		`read -p "say: " x; echo after`,                         // builtin waiting on input
	} {
		t.Run(cmd, func(t *testing.T) {
			h := start(t)
			h.begin(1, cmd)
			// Interrupt is a no-op until bash has started the command, so
			// keep pressing ^C like a user would.
			stop := make(chan struct{})
			defer close(stop)
			go func() {
				for {
					h.s.Interrupt(1)
					select {
					case <-stop:
						return
					case <-time.After(20 * time.Millisecond):
					}
				}
			}()
			e := h.exit(1)
			if e.Code != 130 || strings.Contains(h.out[1]["stdout"], "after") {
				t.Fatalf("got %+v, stdout %q", e, h.out[1]["stdout"])
			}
			// The session still works afterwards.
			h.run(2, "echo ok")
			if got := h.out[2]["stdout"]; got != "ok\r\n" {
				t.Errorf("after interrupt: %q", got)
			}
		})
	}
}

func TestInputBeforeStartIsRefused(t *testing.T) {
	h := start(t)
	h.begin(1, "echo hi")
	if err := h.s.Input(1, "\x03"); err != ErrNotStarted {
		t.Errorf("Input before start: %v", err)
	}
	h.exit(1)
	if got := h.out[1]["stdout"]; got != "hi\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestQuoting(t *testing.T) {
	h := start(t)
	weird := "it's \\ \"q\" $HOME `x` \x01\t é 世界 \\x41"
	h.run(1, "cat <<'EOF'\n"+weird+"\nEOF")
	if got := h.out[1]["stdout"]; got != weird+"\r\n" {
		t.Errorf("got %q want %q", got, weird)
	}
}

func TestMalformedCommands(t *testing.T) {
	h := start(t)
	for i, c := range []struct {
		cmd, stdout, stderr string // stderr: a substring
		code                int
	}{
		{cmd: "{", stderr: "syntax error", code: 2},
		{cmd: "}", stderr: "syntax error", code: 2},
		{cmd: "echo a; }; echo b; {", stderr: "syntax error", code: 2},
		{cmd: "echo 'unterminated", stderr: "unexpected EOF", code: 2},
		{cmd: "echo a \\", stderr: "unexpected end of file", code: 2},
		{cmd: "cat <<EOF\nunterminated", stderr: "here-document", code: 2},
		{cmd: "echo first\nif then", stderr: "line 2: syntax error", code: 2}, // nothing runs
		{cmd: "echo hi # comment", stdout: "hi\r\n"},
		{cmd: "echo $'\\x7d'", stdout: "}\r\n"},
	} {
		e := h.run(i+1, c.cmd)
		out := h.out[i+1]
		if e.Code != c.code || out["stdout"] != c.stdout || !strings.Contains(out["stderr"], c.stderr) {
			t.Errorf("%q: code %d stdout %q stderr %q", c.cmd, e.Code, out["stdout"], out["stderr"])
		}
	}
}

func TestEmptyCommandsKeepStatus(t *testing.T) {
	h := start(t)
	h.run(1, "false")
	for i, cmd := range []string{"", "  \n\t\n", "# just a comment", "  # one\n\n# two"} {
		if e := h.run(i+2, cmd); e.Code != 1 || len(h.out[i+2]) != 0 {
			t.Errorf("%q: code %d output %q", cmd, e.Code, h.out[i+2])
		}
	}
	h.run(10, `echo "$?"`)
	if got := h.out[10]["stdout"]; got != "1\r\n" {
		t.Errorf("$? after empty commands: %q", got)
	}
}

func TestPromptSemantics(t *testing.T) {
	h := start(t)
	h.run(1, "declare -A m=([a]=1); declare n=2")
	h.run(2, `echo "${m[a]} $n [$1] [$#]"`)
	if got := h.out[2]["stdout"]; got != "1 2 [] [0]\r\n" {
		t.Errorf("stdout %q", got)
	}
	e := h.run(3, "return 4")
	if e.Code != 4 {
		t.Errorf("return: code %d", e.Code)
	}
}

func TestStartupFiles(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(home+"/.profile", []byte(`
echo "profile loaded"
PS1='MYPROMPT$ '
PROMPT_COMMAND='echo "hook sees $?"'
export FROM_PROFILE=yes
`), 0o644)
	h := startWith(t, Options{Dir: home})
	h.run(1, "echo $FROM_PROFILE; false")
	all := h.out[0]["stdout"] + h.out[1]["stdout"]
	if !strings.Contains(h.out[0]["stdout"], "profile loaded") {
		t.Errorf("startup output %q", h.out[0]["stdout"])
	}
	if h.out[1]["stdout"] != "yes\r\nhook sees 1\r\n" {
		t.Errorf("command output %q", h.out[1]["stdout"])
	}
	if strings.Contains(all, "MYPROMPT") {
		t.Errorf("prompt was printed: %q", all)
	}
}

func TestBusy(t *testing.T) {
	h := start(t)
	h.begin(1, "sleep 0.3")
	if err := h.s.Run(2, "true"); err != ErrBusy {
		t.Errorf("got %v, want ErrBusy", err)
	}
}

func TestExecRedirectDoesNotBreakSession(t *testing.T) {
	h := start(t)
	h.run(1, "exec >/dev/null 2>&1")
	h.run(2, "echo still here")
	if got := h.out[2]["stdout"]; got != "still here\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestExitClosesSession(t *testing.T) { testExit(t, start(t)) }

func TestHistory(t *testing.T) {
	home := t.TempDir()
	// The profile moves the history file; bash should load and append to it.
	os.WriteFile(home+"/.profile", []byte("HISTFILE=~/custom_history\n"), 0o644)
	os.WriteFile(home+"/custom_history", []byte("from last time\n"), 0o644)
	h := startWith(t, Options{Dir: home})

	h.run(1, "echo one")
	h.run(2, "history")
	got := h.out[2]["stdout"]
	for _, want := range []string{"from last time", "echo one", "history"} {
		if !strings.Contains(got, want) {
			t.Errorf("history missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "__rc") || strings.Contains(got, "source") {
		t.Errorf("history has protocol lines:\n%s", got)
	}
	saved, _ := os.ReadFile(home + "/custom_history")
	if !strings.Contains(string(saved), "echo one") {
		t.Errorf("history file: %q", saved)
	}
}

// A program that takes the full screen is known to read keys by then, not up
// to a poll later: a key typed as it shows is the program's.
func TestModeBeforeScreen(t *testing.T) {
	h := start(t)
	for id := 1; id <= 5; id++ {
		h.run(id, `stty raw -echo; printf '\e[?1049h'; sleep 0.15; printf '\e[?1049l'; stty sane`)
		raw := false
		for _, e := range h.log {
			switch e := e.(type) {
			case Mode:
				raw = !e.Canonical
			case Screen:
				if e.ID == id && e.Alternate && !raw {
					t.Errorf("command %d: the screen came before the mode", id)
				}
			}
		}
	}
}

func TestAltScreenEvents(t *testing.T) {
	h := start(t)
	h.run(1, `printf 'before\e[?1049hfull screen\e[?1049lafter\n'`)
	var got []bool
	for _, e := range logged[Screen](h) {
		got = append(got, e.Alternate)
	}
	if len(got) != 2 || !got[0] || got[1] {
		t.Errorf("screen events %v", got)
	}
}

func TestJobEvents(t *testing.T) {
	h := start(t)
	h.run(1, "sleep 0.4; sleep 0.4")
	groups := map[int]bool{}
	for _, e := range logged[Job](h) {
		if e.Pgid != 0 {
			if e.Name != "sleep" {
				t.Errorf("job name %q", e.Name)
			}
			groups[e.Pgid] = true
		}
	}
	if len(groups) != 2 {
		t.Errorf("want two foreground groups, got %v; events %+v", groups, h.log)
	}
}

func TestStop(t *testing.T) {
	for _, c := range []struct {
		name, cmd string
		code      int
		within    time.Duration
	}{
		{"SIGINT", "sleep 30", 130, time.Second},
		{"ignores SIGINT", `bash -c 'trap "" INT; echo ready; sleep 30'`, 143, 2 * time.Second},
		{"ignores SIGINT and SIGTERM", `bash -c 'trap "" INT TERM; echo ready; sleep 30'`, 137, 3 * time.Second},
		{"rest of list", "sleep 30; echo reached", 130, time.Second},
		{"builtin loop", "while :; do :; done", 130, time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := start(t)
			h.begin(1, c.cmd)
			// Once it ignores signals, if it does; otherwise before bash
			// has started it: Stop waits.
			if strings.Contains(c.cmd, "ready") {
				until(h, func(Output) bool { return strings.Contains(h.out[1]["stdout"], "ready") })
			}
			began := time.Now()
			h.s.Stop(1)
			e := until(h, func(Exit) bool { return true })
			if took := time.Since(began); e.Code != c.code || took > c.within+500*time.Millisecond {
				t.Errorf("code %d after %v; want %d within %v", e.Code, took, c.code, c.within)
			}
			if strings.Contains(h.out[1]["stdout"], "reached") {
				t.Error("stop let the rest of the list run")
			}
			h.run(2, "echo alive")
			if h.out[2]["stdout"] != "alive\r\n" {
				t.Errorf("after stop: %q", h.out[2]["stdout"])
			}
		})
	}
}

// A command can put its hook in place of ours, which it runs itself, as
// starship's does.
func TestPromptCommandReplaced(t *testing.T) {
	h := start(t)
	h.run(1, `old=$PROMPT_COMMAND; hook() { eval "$old"; echo hook; }; PROMPT_COMMAND=hook`)
	for id := 2; id < 4; id++ {
		if e := h.run(id, "echo hi; false"); e.Code != 1 || h.text(id) != "hi\r\nhook\r\n" {
			t.Errorf("%d: %+v %q", id, e, h.out[id])
		}
	}
	h.run(4, "hook2() { echo hook2; }; PROMPT_COMMAND=\"$PROMPT_COMMAND; hook2\"; set -u")
	if h.run(5, "echo hi"); h.text(5) != "hi\r\nhook\r\nhook2\r\n" {
		t.Errorf("a second: %q", h.out[5])
	}
}

func TestHistoryAndCompletionRequests(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(home+"/.profile", []byte(`
HISTFILE=~/.hist
PROMPT_COMMAND='echo hook >> ~/hooks'
complete -W 'start stop status' svc
_mycomp() { COMPREPLY=(one two "$2-x" "$COMP_CWORD:$3"); }
complete -F _mycomp my
_fd() { local IFS=$'\n'; compopt -o filenames; COMPREPLY=($(compgen -f -- "$2")); }
complete -F _fd fd
_fq() { local IFS=$'\n' q; printf -v q %q "${COMP_WORDS[COMP_CWORD]}"; compopt -o filenames; COMPREPLY=($(compgen -f -- "$q")); }
complete -F _fq fq
_ns() { compopt -o nospace; COMPREPLY=(--opt=); }
complete -F _ns ns
`), 0o644)
	os.WriteFile(home+"/.hist", []byte("echo from file\n"), 0o644)
	for _, f := range []string{"alpha.txt", "alpha beta.txt", "adir/x"} {
		os.MkdirAll(home+"/"+f[:strings.LastIndex("/"+f, "/")], 0o755)
		os.WriteFile(home+"/"+f, nil, 0o644)
	}
	h := startWith(t, Options{Dir: home})
	h.run(1, "false")
	h.run(2, "echo 'multi\nline' >/dev/null; false")

	want := []string{"echo from file", "false", "echo 'multi\nline' >/dev/null; false"}
	if got := h.history(); !slices.Equal(got, want) {
		t.Errorf("history %q", got)
	}

	inserts := func(e Completions) (out []string) {
		for _, c := range e.Items {
			out = append(out, c.Insert)
		}
		return out
	}
	for i, c := range []struct {
		before string
		want   []string
	}{
		{"svc st", []string{"start", "status", "stop"}},
		{"my t", []string{"1:my", "one", "t-x", "two"}},
		{"cat al", []string{`alpha\ beta.txt`, "alpha.txt"}},
		{"cat 'alpha b", []string{"'alpha beta.txt'"}},
		{"cat ad", []string{"adir/"}},
		{"cat adir/", []string{"adir/x"}},
		{"echo $HOM", []string{"$HOME"}},
		{"ls; ech", []string{"echo"}},
		// bash-completion's way: options set by the function with compopt.
		{"fd ad", []string{"adir/"}},
		{"fd al", []string{`alpha\ beta.txt`, "alpha.txt"}},
		{"ns -", []string{"--opt="}},
		// bash-completion's _filedir: the word as typed (COMP_WORDS),
		// quoted again for compgen, which unquotes it twice, as in
		// readline's completion.
		{`fq alpha\ `, []string{`alpha\ beta.txt`}},
		{`fq "alpha `, []string{`"alpha beta.txt"`}},
		{`fq 'alpha `, []string{`'alpha beta.txt'`}},
	} {
		e := h.complete(10+i, c.before)
		if got := inserts(e); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q", c.before, got)
		}
	}
	if e := h.complete(30, "cat adir/"); e.Word != "adir/" || e.Items[0].Label != "x" || e.Items[0].NoSpace {
		t.Errorf("file in a directory: word %q, %+v", e.Word, e.Items)
	}
	if e := h.complete(31, "cat ad"); !e.Items[0].NoSpace {
		t.Error("a directory should take no space after it")
	}
	if e := h.complete(32, "ns -"); !e.Items[0].NoSpace {
		t.Error("compopt -o nospace should leave no space")
	}

	// Neither kind of request changes $? or runs the user's hooks.
	h.run(3, `echo "$?"; grep -c hook ~/hooks`)
	if got := h.out[3]["stdout"]; got != "1\r\n2\r\n" {
		t.Errorf("$? and hook runs after requests: %q", got)
	}

	h.begin(4, "sleep 5")
	if err := h.s.Complete(40, 4, "ec"); err != ErrNoPrompt {
		t.Errorf("completing in a program that isn't reading: %v", err)
	}
	if err := h.s.Complete(41, 0, "ec"); err != ErrBusy {
		t.Errorf("completing a command line while one runs: %v", err)
	}
	if err := h.s.Complete(42, 3, "ec"); err != ErrNotRunning {
		t.Errorf("completing in a command that's finished: %v", err)
	}
	if err := h.s.Input(3, "x"); err != ErrNotRunning {
		t.Errorf("input to a command that's finished: %v", err)
	}
}

func TestCompleteInReadlineProgram(t *testing.T) {
	const python = "/usr/bin/python3" // linked with GNU readline on Debian and Ubuntu
	if _, err := os.Stat(python); err != nil {
		t.Skip("no " + python)
	}
	needReadline(t)
	h := start(t)
	h.complete(50, "ec") // idle: bash completes

	h.begin(1, "PYTHON_BASIC_REPL=1 "+python+" -q")
	reading := false // said before its prompt or after
	until(h, func(e Event) bool {
		if e, ok := e.(Mode); ok {
			reading = !e.Canonical
		}
		return reading && strings.Contains(h.out[1]["stdout"], ">>> ")
	})

	if err := h.s.Complete(51, 1, "x = pri"); err != nil {
		t.Fatal(err)
	}
	e := until(h, func(e Completions) bool { return e.Req == 51 })
	var labels []string
	for _, c := range e.Items {
		labels = append(labels, c.Label)
	}
	if e.Word != "pri" || !slices.Contains(labels, "print(") {
		t.Errorf("word %q, items %q", e.Word, labels)
	}
	if out := h.out[1]["stdout"]; strings.Contains(out, "print(") || strings.Contains(out, "__rc_") {
		t.Errorf("the exchange showed in the output: %q", out)
	}

	// Readline's line is empty again, and the REPL works.
	h.s.Input(1, "print(6*7)\n")
	until(h, func(Output) bool { return strings.Contains(h.out[1]["stdout"], "42") })
	if out := h.out[1]["stdout"]; strings.Contains(out, "pri"+"print") {
		t.Errorf("leftover text in readline's line: %q", out)
	}
	h.s.Input(1, "\x04")
	h.exit(1)

	// A program that isn't in readline is refused.
	h.begin(2, "sleep 5")
	time.Sleep(200 * time.Millisecond)
	if err := h.s.Complete(52, 2, "x"); err != ErrNoPrompt {
		t.Errorf("completing in sleep: %v", err)
	}
}

// Closing a session ends what it started, running in the background or the
// foreground, as closing a terminal does; nohup still keeps a program.
func TestCloseHangsUpJobs(t *testing.T) {
	h := start(t)
	dir := t.TempDir()
	pid := func(name string) int {
		t.Helper()
		var b []byte
		for i := 0; i < 50 && len(b) == 0; i++ {
			b, _ = os.ReadFile(filepath.Join(dir, name))
			time.Sleep(20 * time.Millisecond)
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			t.Fatalf("%s: %q", name, b)
		}
		return n
	}
	h.run(1, fmt.Sprintf("sleep 600 & echo $! > %s/bg; nohup sleep 600 >/dev/null 2>&1 & echo $! > %s/nohup", dir, dir))
	h.begin(2, fmt.Sprintf("sh -c 'echo $$ > %s/fg; exec sleep 600'", dir))
	bg, kept, fg := pid("bg"), pid("nohup"), pid("fg")
	t.Cleanup(func() { syscall.Kill(kept, syscall.SIGKILL) })

	h.s.Close()
	alive := func(pid int) bool {
		// Zombies count as gone: their parent, bash, is gone too, and init
		// reaps them.
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return syscall.Kill(pid, 0) == nil
		}
		s := string(b)
		return strings.Fields(s[strings.LastIndexByte(s, ')')+1:])[0] != "Z"
	}
	deadline := time.Now().Add(3 * time.Second)
	for (alive(bg) || alive(fg)) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if alive(bg) {
		t.Error("a background job outlived the session")
	}
	if alive(fg) {
		t.Error("the running command outlived the session")
	}
	if !alive(kept) {
		t.Error("nohup didn't keep its program")
	}
}

func TestHistoryDuringCommand(t *testing.T) {
	h := start(t)
	h.begin(1, "sleep 0.3")
	if err := h.s.History(); err != nil {
		t.Fatalf("History while running: %v", err)
	}
	e := until(h, func(History) bool { return true })
	if !slices.Contains(e.Entries, "sleep 0.3") {
		t.Errorf("history %q, want it after the command", e.Entries)
	}
	if !seen(h, func(e Exit) bool { return e.ID == 1 }) {
		t.Error("history came before the command finished")
	}
}

func TestModesResetBetweenCommands(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(home+"/.profile", []byte("stty -echoctl\n"), 0o644)
	testModesReset(t, startWith(t, Options{Dir: home}))
}

func TestMove(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	h := startWith(t, Options{Dir: home})
	testMove(t, h, home)
	// The user's prompt hooks (direnv's, say) run after a move, as after a
	// command.
	h.run(5, `PROMPT_COMMAND+=('echo "$PWD" >~/hooked')`)
	if err := h.s.Move(true); err != nil {
		t.Fatal(err)
	}
	e := until(h, func(Dir) bool { return true })
	time.Sleep(100 * time.Millisecond)
	if b, _ := os.ReadFile(home + "/hooked"); string(b) != e.Dir+"\n" {
		t.Errorf("hooked %q, moved to %q", b, e.Dir)
	}
}

func TestEOF(t *testing.T) { testEOF(t, start(t)) }

func TestVars(t *testing.T) {
	type step struct{ cmd, venv, name string }
	shells := map[string][]step{
		"bash": {
			{`export VIRTUAL_ENV=/p/.venv; name="a b"`, "/p/.venv", "a b"},
			{`unset VIRTUAL_ENV`, "", "a b"},
		},
		"zsh": {
			{`export VIRTUAL_ENV=/p/.venv; name="a b"`, "/p/.venv", "a b"},
			{`unset VIRTUAL_ENV`, "", "a b"},
		},
		"osh": {
			{`export VIRTUAL_ENV=/p/.venv; name="a b"`, "/p/.venv", "a b"},
			{`unset VIRTUAL_ENV`, "", "a b"},
		},
		"ysh": {
			{`setglobal ENV.VIRTUAL_ENV = "/p/.venv"; setglobal ENV.name = "a b"`, "/p/.venv", "a b"},
			{`setglobal ENV.VIRTUAL_ENV = ""`, "", "a b"},
		},
		"fish": {
			{`set -gx VIRTUAL_ENV /p/.venv; set -g name "a b"`, "/p/.venv", "a b"},
			{`set -e VIRTUAL_ENV`, "", "a b"},
		},
	}
	for shell, steps := range shells {
		t.Run(shell, func(t *testing.T) {
			h := startWith(t, Options{Shell: shell, Dir: t.TempDir(), Vars: []string{"VIRTUAL_ENV", "name"}})
			any := func(Vars) bool { return true }
			if e := until(h, any); e.Vars["VIRTUAL_ENV"] != "" || e.Vars["name"] != "" {
				t.Errorf("at the start: %v", e.Vars)
			}
			id := 1
			for _, st := range steps {
				// Its vars may come before its Exit, or after.
				h.log = nil
				h.run(id, st.cmd)
				id++
				if len(logged[Vars](h)) == 0 {
					until(h, any)
				}
				e := logged[Vars](h)[0]
				if e.Vars["VIRTUAL_ENV"] != st.venv || e.Vars["name"] != st.name {
					t.Errorf("after %s: %v", st.cmd, e.Vars)
				}
				// Unchanged by the next, it isn't reported again.
				h.log = nil
				h.run(id, "true")
				id++
				h.run(id, "true") // by now, the last one's vars were read
				id++
				for _, e := range logged[Vars](h) {
					t.Errorf("reported unchanged: %v", e.Vars)
				}
			}
			h.run(id, `env | grep "^RAGGEDY_VARS="`)
			if got := h.text(id); got != "" {
				t.Errorf("commands see RAGGEDY_VARS: %q", got)
			}
		})
	}
}

// What bash keeps from one command to the next, though ours run between.
func TestCarriesOver(t *testing.T) {
	h := start(t)
	for i, c := range []struct{ cmd, stdout, stderr string }{
		{"mkdir -p some/dir", "", ""},
		{"echo $_", "some/dir\r\n", ""},
		{"false | (exit 3) | true", "", ""},
		{"echo ${PIPESTATUS[@]} $?", "1 3 0 0\r\n", ""},
		{"echo ${PIPESTATUS[@]}", "0\r\n", ""},
		// History expansion, shown first, as at bash's prompt.
		{"echo one two", "one two\r\n", ""},
		{"echo sudo !!", "sudo echo one two\r\n", "echo sudo echo one two\n"},
		{"echo !$ 'a!b' wow!", "two a!b wow!\r\n", "echo two 'a!b' wow!\n"},
		{"!nope; echo no", "", "bash: history: !nope; echo no: history expansion failed\n"},
		// A trace is of the command alone.
		{"set -x", "", ""},
		{"echo traced", "traced\r\n", "++ echo traced\n"},
		{"{ set +x; } 2>/dev/null", "", ""},
		{"set -u; echo $nope", "", "bash: nope: unbound variable\n"},
		{"echo fine", "fine\r\n", ""},
	} {
		h.run(i+1, c.cmd)
		if out := h.out[i+1]; out["stdout"] != c.stdout || out["stderr"] != c.stderr {
			t.Errorf("%q: stdout %q stderr %q", c.cmd, out["stdout"], out["stderr"])
		}
	}
	// tmux needs the terminal by its own name.
	if h.run(30, "tty"); !strings.HasPrefix(h.out[30]["stdout"], "/dev/pts/") && !strings.HasPrefix(h.out[30]["stdout"], "/dev/ttys") {
		t.Errorf("tty: %q", h.out[30]["stdout"])
	}
}

func TestUnread(t *testing.T) { testUnread(t, start(t)) }

func TestSuspend(t *testing.T) { testSuspend(t, start(t)) }

func TestGoTo(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testGoTo(t, startWith(t, Options{Dir: home}), home)
}

func TestVariables(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(home+"/.profile", []byte("mine=1\n"), 0o644)
	h := startWith(t, Options{Dir: home})
	testVariables(t, h, []string{"x='a\nb'; export Y=2; arr=(1 'two three'); declare unset_"},
		map[string]string{"x": "a\nb", "Y": "x 2", "arr": `([0]="1" [1]="two three")`, "HOME": "x " + home, "mine": "", "IFS": "", "unset_": ""})
	h.run(91, "echo $?")
	if h.text(91) != "1\r\n" {
		t.Errorf("$? is %q", h.text(91))
	}
}
