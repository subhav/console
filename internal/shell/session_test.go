package shell

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Sessions, as they are with bash.

// What a command leaves for the next, though ours run between.
func TestCarriesOver(t *testing.T) {
	h := start(t, "bash")
	h.check(
		step{"mkdir -p some/dir", "", "", 0},
		step{"echo $_", "some/dir\r\n", "", 0},
		step{"false | (exit 3) | true", "", "", 0},
		step{"echo ${PIPESTATUS[@]} $?", "1 3 0 0\r\n", "", 0},
		step{"echo ${PIPESTATUS[@]}", "0\r\n", "", 0},
		step{"declare -A m=([a]=1); declare n=2", "", "", 0},
		step{`echo "${m[a]} $n [$1] [$#]"`, "1 2 [] [0]\r\n", "", 0},
		step{"return 4", "", "", 4},
		// With nothing to run, not even $? changes.
		step{"", "", "", 4},
		step{"  \n\t\n", "", "", 4},
		step{"# just a comment", "", "", 4},
		step{"  # one\n\n# two", "", "", 4},
		step{`echo "$?"`, "4\r\n", "", 0},
		// History expansion, shown first, as at bash's prompt.
		step{"echo one two", "one two\r\n", "", 0},
		step{"echo sudo !!", "sudo echo one two\r\n", "echo sudo echo one two\n", 0},
		step{"echo !$ 'a!b' wow!", "two a!b wow!\r\n", "echo two 'a!b' wow!\n", 0},
		step{"!nope; echo no", "", "bash: history: !nope; echo no: history expansion failed\n", 1},
		// A trace is of the command alone.
		step{"set -x", "", "", 0},
		step{"echo traced", "traced\r\n", "++ echo traced\n", 0},
		step{"{ set +x; } 2>/dev/null", "", "", 0},
		step{"set -u; echo $nope", "", "bash: nope: unbound variable\n", 1},
		step{"echo fine", "fine\r\n", "", 0},
		// The session's own aren't the command's to lose.
		step{"exec >/dev/null 2>&1", "", "", 0},
		step{"echo still here", "still here\r\n", "", 0},
	)
	// tmux needs the terminal by its own name.
	if e := h.run("tty"); !strings.HasPrefix(e.stdout, "/dev/pts/") && !strings.HasPrefix(e.stdout, "/dev/ttys") {
		t.Errorf("tty: %+v", e)
	}
}

// Commands reach bash as they were typed, whole or not.
func TestQuoting(t *testing.T) {
	const weird = "it's \\ \"q\" $HOME `x` \x01\t é 世界 \\x41"
	start(t, "bash").check(
		step{"cat <<'EOF'\n" + weird + "\nEOF", weird + "\r\n", "", 0},
		step{"{", "", "syntax error", 2},
		step{"}", "", "syntax error", 2},
		step{"echo a; }; echo b; {", "", "syntax error", 2},
		step{"echo 'unterminated", "", "unexpected EOF", 2},
		step{"echo a \\", "", "unexpected end of file", 2},
		step{"cat <<EOF\nunterminated", "", "here-document", 2},
		step{"echo first\nif then", "", "line 2: syntax error", 2}, // nothing runs
		step{"echo hi # comment", "hi\r\n", "", 0},
		step{"echo $'\\x7d'", "}\r\n", "", 0},
	)
}

func TestStdinAndStdoutAreTerminal(t *testing.T) {
	start(t, "bash").check(step{cmd: `[ -t 0 ] && [ -t 1 ] && [ ! -t 2 ] && echo yes; echo hi > /dev/tty`, stdout: "yes\r\nhi\r\n"})
}

// ^C pressed from the start, over and over, as a user would: it does nothing
// until bash has started the command.
func TestInterruptAtOnce(t *testing.T) {
	for _, cmd := range []string{
		"for i in 1 2 3; do echo $i; sleep 5; done; echo after", // job in a loop
		"while :; do :; done; echo after",                       // builtins only: bash itself gets SIGINT
		"f() { sleep 5; echo after; }; f; echo after",           // job in a function
		`read -p "say: " x; echo after`,                         // builtin waiting on input
	} {
		t.Run(cmd, func(t *testing.T) {
			h := start(t, "bash")
			id := h.begin(cmd)
			stop := make(chan struct{})
			defer close(stop)
			go func() {
				for {
					h.s.Interrupt(id)
					select {
					case <-stop:
						return
					case <-time.After(20 * time.Millisecond):
					}
				}
			}()
			if e := h.exit(id); e.Code != 130 || strings.Contains(e.stdout, "after") {
				t.Fatalf("%+v", e)
			}
			h.alive()
		})
	}
}

// What a session refuses, by when it's asked.
func TestRefused(t *testing.T) {
	h := start(t, "bash")
	want := func(what string, got, want error) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	id := h.begin("sleep 0.3; echo hi")
	want("input before it starts", h.s.Input(id, "\x03"), ErrNotStarted)
	want("another command", h.s.Run(100, "true"), ErrBusy)
	if e := h.exit(id); e.stdout != "hi\r\n" {
		t.Errorf("%+v", e)
	}
	want("input to a command that's finished", h.s.Input(id, "x"), ErrNotRunning)
	want("its program's history", h.s.ProgramHistory(id), ErrNotRunning)

	running := h.begin("sleep 5")
	h.job(running, "sleep")
	want("completing in a program that isn't reading", h.s.Complete(101, running, "ec"), ErrNoPrompt)
	want("completing a command line while one runs", h.s.Complete(102, 0, "ec"), ErrBusy)
	want("completing in a command that's finished", h.s.Complete(103, id, "ec"), ErrNotRunning)
}

func TestStartupFiles(t *testing.T) {
	h := startIn(t, "bash", newHome(t, files{".profile": `
echo "profile loaded"
PS1='MYPROMPT$ '
PROMPT_COMMAND='echo "hook sees $?"'
export FROM_PROFILE=yes
`}))
	h.check(step{"echo $FROM_PROFILE; false", "yes\r\nhook sees 1\r\n", "", 1})
	if out := h.stdout(0); !strings.Contains(out, "profile loaded") || strings.Contains(out, "MYPROMPT") {
		t.Errorf("startup output %q", out)
	}
}

func TestHistory(t *testing.T) {
	// The profile moves the history file; bash should load and append to it.
	h := startIn(t, "bash", newHome(t, files{
		".profile":       "HISTFILE=~/custom_history\n",
		"custom_history": "from last time\n",
	}))
	h.run("echo one")
	got := h.run("history").stdout
	for _, want := range []string{"from last time", "echo one", "history"} {
		if !strings.Contains(got, want) {
			t.Errorf("history missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "__rc") || strings.Contains(got, "source") {
		t.Errorf("history has protocol lines:\n%s", got)
	}
	if saved := h.read("custom_history"); !strings.Contains(saved, "echo one") {
		t.Errorf("history file: %q", saved)
	}
}

func TestHistoryDuringCommand(t *testing.T) {
	h := start(t, "bash")
	id := h.begin("sleep 0.3")
	h.history("sleep 0.3")
	if !seen(h, func(e Exit) bool { return e.ID == id }) {
		t.Error("history came before the command finished")
	}
}

// A program that takes the full screen is known to read keys by then, not up
// to a poll later: a key typed as it shows is the program's.
func TestModeBeforeScreen(t *testing.T) {
	h := start(t, "bash")
	for range 5 {
		h.log = nil
		h.run(`stty raw -echo; printf '\e[?1049h'; sleep 0.15; printf '\e[?1049l'; stty sane`)
		raw := false
		for _, e := range h.log {
			switch e := e.(type) {
			case Mode:
				raw = !e.Canonical
			case Screen:
				if e.Alternate && !raw {
					t.Errorf("command %d: the screen came before the mode", e.ID)
				}
			}
		}
	}
}

func TestAltScreenEvents(t *testing.T) {
	h := start(t, "bash")
	h.run(`printf 'before\e[?1049hfull screen\e[?1049lafter\n'`)
	var got []bool
	for _, e := range logged[Screen](h) {
		got = append(got, e.Alternate)
	}
	if !slices.Equal(got, []bool{true, false}) {
		t.Errorf("screen events %v", got)
	}
}

func TestJobEvents(t *testing.T) {
	h := start(t, "bash")
	h.run("sleep 0.4; sleep 0.4")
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
			h := start(t, "bash")
			id := h.begin(c.cmd)
			// Once it ignores signals, if it does; otherwise before bash
			// has started it: Stop waits.
			if strings.Contains(c.cmd, "ready") {
				until(h, func(Output) bool { return strings.Contains(h.stdout(id), "ready") })
			}
			began := time.Now()
			h.s.Stop(id)
			e := h.exit(id)
			if took := time.Since(began); e.Code != c.code || took > c.within+500*time.Millisecond {
				t.Errorf("code %d after %v; want %d within %v", e.Code, took, c.code, c.within)
			}
			if strings.Contains(e.stdout, "reached") {
				t.Error("stop let the rest of the list run")
			}
			h.alive()
		})
	}
}

// A command can put its hook in place of ours, which it runs itself, as
// starship's does.
func TestPromptCommandReplaced(t *testing.T) {
	start(t, "bash").check(
		step{`old=$PROMPT_COMMAND; hook() { eval "$old"; echo hook; }; PROMPT_COMMAND=hook`, "hook\r\n", "", 0},
		step{"echo hi; false", "hi\r\nhook\r\n", "", 1},
		step{"echo hi; false", "hi\r\nhook\r\n", "", 1},
		step{"hook2() { echo hook2; }; PROMPT_COMMAND=\"$PROMPT_COMMAND; hook2\"; set -u", "hook\r\nhook2\r\n", "", 0},
		step{"echo hi", "hi\r\nhook\r\nhook2\r\n", "", 0},
	)
}

func TestHistoryAndCompletionRequests(t *testing.T) {
	h := startIn(t, "bash", newHome(t, files{
		".hist":     "echo from file\n",
		"alpha.txt": "", "alpha beta.txt": "", "adir/x": "",
		".profile": `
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
`}))
	h.run("false")
	h.run("echo 'multi\nline' >/dev/null; false")
	h.history("echo from file", "false", "echo 'multi\nline' >/dev/null; false")

	h.inserts("svc st", "start", "status", "stop")
	h.inserts("my t", "1:my", "one", "t-x", "two")
	h.inserts("cat al", `alpha\ beta.txt`, "alpha.txt")
	h.inserts("cat 'alpha b", "'alpha beta.txt'")
	h.inserts("echo $HOM", "$HOME")
	h.inserts("ls; ech", "echo")
	// bash-completion's way: options set by the function with compopt.
	h.inserts("fd ad", "adir/")
	h.inserts("fd al", `alpha\ beta.txt`, "alpha.txt")
	// bash-completion's _filedir: the word as typed (COMP_WORDS), quoted
	// again for compgen, which unquotes it twice, as in readline's completion.
	h.inserts(`fq alpha\ `, `alpha\ beta.txt`)
	h.inserts(`fq "alpha `, `"alpha beta.txt"`)
	h.inserts(`fq 'alpha `, `'alpha beta.txt'`)
	h.completes("cat adir/", "adir/", Completion{Label: "x", Insert: "adir/x"})
	h.completes("cat ad", "ad", Completion{Label: "adir/", Insert: "adir/", NoSpace: true})
	h.completes("ns -", "-", Completion{Label: "--opt=", Insert: "--opt=", NoSpace: true})

	// Neither kind of request changes $? or runs the user's hooks.
	h.check(step{cmd: `echo "$?"; grep -c hook ~/hooks`, stdout: "1\r\n2\r\n"})
}

func TestCompleteInReadlineProgram(t *testing.T) {
	needReadline(t)
	needPython(t, "True")
	h := start(t, "bash")
	h.complete("ec") // idle: bash completes

	id := h.begin("PYTHON_BASIC_REPL=1 " + python + " -q")
	reading := false // said before its prompt or after
	until(h, func(e Event) bool {
		if e, ok := e.(Mode); ok {
			reading = !e.Canonical
		}
		return reading && strings.Contains(h.stdout(id), ">>> ")
	})

	req := h.next()
	if err := h.s.Complete(req, id, "x = pri"); err != nil {
		t.Fatal(err)
	}
	e := until(h, func(e Completions) bool { return e.Req == req })
	if e.Word != "pri" || !slices.ContainsFunc(e.Items, func(c Completion) bool { return c.Label == "print(" }) {
		t.Errorf("word %q, items %+v", e.Word, e.Items)
	}
	if out := h.stdout(id); strings.Contains(out, "print(") || strings.Contains(out, "__rc_") {
		t.Errorf("the exchange showed in the output: %q", out)
	}

	// Readline's line is empty again, and the REPL works.
	h.input(id, "print(6*7)\n")
	until(h, func(Output) bool { return strings.Contains(h.stdout(id), "42") })
	if out := h.stdout(id); strings.Contains(out, "pri"+"print") {
		t.Errorf("leftover text in readline's line: %q", out)
	}
	h.input(id, "\x04")
	h.exit(id)
}

// Closing a session ends what it started, running in the background or the
// foreground, as closing a terminal does; nohup still keeps a program.
func TestCloseHangsUpJobs(t *testing.T) {
	h := start(t, "bash")
	pid := func(name string) int {
		t.Helper()
		for range 50 {
			if n, err := strconv.Atoi(strings.TrimSpace(h.read(name))); err == nil {
				return n
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s: %q", name, h.read(name))
		return 0
	}
	h.run("sleep 600 & echo $! > bg; nohup sleep 600 >/dev/null 2>&1 & echo $! > nohup")
	h.begin("sh -c 'echo $$ > fg; exec sleep 600'")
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

// The user's prompt hooks (direnv's, say) run after a move, as after a
// command.
func TestMoveRunsHooks(t *testing.T) {
	h := start(t, "bash")
	h.run("cd /")
	h.run(`PROMPT_COMMAND+=('echo "$PWD" >~/hooked')`)
	h.moved(h.s.Move(true), h.home)
	time.Sleep(100 * time.Millisecond)
	if got := h.read("hooked"); got != h.home+"\n" {
		t.Errorf("hooked %q, moved to %q", got, h.home)
	}
}
