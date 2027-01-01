//go:build unix

package shell

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// What shells do alike, where a transcript (transcript_test.go) would not do.

// rcfile is a startup file of each shell there is, for a session's.
var rcfile = map[string]string{
	"bash": ".profile",
	"zsh":  ".zshrc",
	"fish": ".config/fish/config.fish",
	"osh":  ".config/oils/oshrc",
	"ysh":  ".config/oils/yshrc",
	"ash":  ".profile",
	"dash": ".profile",
	"pwsh": ".config/powershell/profile.ps1",
}

func runKeeper() {} // which is Windows'

func testEnv(home string) []string { return []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")} }

const transcripts = "testdata/*.txt"

// each runs a test with each of the shells, or with none given, all there are,
// but for PowerShell, whose commands are its own (see powershell_test.go).
func each(t *testing.T, test func(t *testing.T, shell string), shells ...string) {
	if len(shells) == 0 {
		for shell := range rcfile {
			if shell != "pwsh" {
				shells = append(shells, shell)
			}
		}
	}
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			test(t, shell)
		})
	}
}

// echoStatus says how the last command ended.
func echoStatus(shell string) string {
	if shell == "fish" {
		return "echo $status"
	}
	return "echo $?"
}

// An interrupted command does no more, and the shell goes on.
func TestInterrupt(t *testing.T) {
	posix := []string{
		"sleep 5; echo after",
		"while :; do :; done; echo after", // the shell itself gets SIGINT
		"read x; echo after",
		"for i in 1 2; do sleep 5; done; echo after",
		"f() { sleep 5; echo after; }; f; echo after",
		"x=$(sleep 5; echo no); echo after",
	}
	ysh := []string{
		"sleep 5; echo after",
		"while (true) { true }; echo after",
		"proc f { sleep 5; echo after }; f; echo after",
	}
	fish := []string{
		"sleep 5; echo after",
		"while true; end",
		"function f; while true; end; end; f; echo after",
	}
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		commands := posix
		switch shell {
		case "ysh":
			commands = ysh
		case "fish":
			commands = fish
		}
		for _, cmd := range commands {
			id := h.begin(cmd)
			time.Sleep(200 * time.Millisecond)
			h.s.Interrupt(id)
			if e := h.exit(id); e.Code != 130 || strings.Contains(e.stdout, "after") {
				t.Errorf("%q: %+v", cmd, e)
			}
			h.check(step{cmd: echoStatus(shell), stdout: "130\r\n"})
		}
	})
}

// Stop ends a loop, not only what runs in it.
func TestStopLoop(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		cmd := "while true; do sleep 1; done"
		switch shell {
		case "ysh":
			cmd = "while (true) { sleep 1 }"
		case "fish":
			cmd = "while true; sleep 1; end"
		}
		id := h.begin(cmd)
		time.Sleep(200 * time.Millisecond)
		h.s.Stop(id)
		h.exit(id)
		h.alive()
	})
}

// repeater says each line it reads, as cat does; but a Mac's cat fails to
// read once it has been suspended, in any terminal.
const repeater = `bash -c 'while read -r x; do echo "$x"; done'`

// A suspended command leaves the shell a job, and it goes on with that. (Oils
// has no jobs without a prompt of its own; fish has a test of its own.)
func TestSuspend(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		id := h.begin(repeater)
		h.job(id, "bash")
		if err := h.s.Suspend(id); err != nil {
			t.Fatal(err)
		}
		if e := h.exit(id); e.Code != 128+int(syscall.SIGTSTP) {
			t.Errorf("suspended: %+v", e)
		}
		id = h.begin("fg")
		h.job(id, "bash")
		h.input(id, "hello\n")
		until(h, func(Output) bool { // in one, or in pieces
			return strings.HasSuffix(h.stdout(id), "hello\r\n")
		})
		h.input(id, "\x04")
		if e := h.exit(id); e.Code != 0 || !strings.HasSuffix(e.stdout, "hello\r\n") {
			t.Errorf("resumed: %+v", e)
		}
	}, "bash", "zsh", "ash", "dash")
}

// moved asks to move, and waits for where that leaves the shell.
func (h *harness) moved(ask error, want string) {
	h.t.Helper()
	if ask != nil {
		h.t.Fatal(ask)
	}
	if e := until(h, func(Dir) bool { return true }); e.Dir != want {
		h.t.Errorf("in %q, want %q", e.Dir, want)
	}
}

// To folders, as no command, and back.
func TestGoTo(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		home := newHome(t, files{"a b/$c/": ""})
		h := startIn(t, shell, home)
		var ways struct{ back, forward bool }
		can := func(back, forward bool) {
			t.Helper()
			if ways.back != back || ways.forward != forward {
				e := until(h, func(Vars) bool { return true })
				ways.back, ways.forward = e.Back, e.Forward
			}
			if ways.back != back || ways.forward != forward {
				t.Errorf("can go %+v", ways)
			}
		}
		h.moved(h.s.GoTo(home+"/a b/$c"), home+"/a b/$c")
		can(true, false)
		h.moved(h.s.GoTo(home+"/none"), home+"/a b/$c")
		can(true, false)
		h.moved(h.s.Move(true), home)
		can(false, true)
		h.moved(h.s.Move(false), home+"/a b/$c")
		can(true, false)
		h.check(step{cmd: "pwd", stdout: home + "/a b/$c\r\n"})
		if err := h.s.GoTo("a"); err == nil {
			t.Error("went to a relative path")
		}
	})
}

// The shell's variables: those exported, and those the user set. What each
// should be has an x first if it's exported, and is "" if it's not listed.
func TestVariables(t *testing.T) {
	const unlisted = ""
	each(t, func(t *testing.T, shell string) {
		var rc, set string
		var want map[string]string
		switch shell {
		case "bash":
			rc, set = "mine=1\n", "x='a\nb'; export Y=2; arr=(1 'two three'); declare unset_"
			want = map[string]string{"x": "a\nb", "Y": "x 2", "arr": `([0]="1" [1]="two three")`, "mine": unlisted, "IFS": unlisted, "unset_": unlisted}
		case "zsh":
			rc, set = "mine=1\n", "x='a\nb'; export Y=2; arr=(1 'two three'); typeset -A m; m[k]='v w'"
			want = map[string]string{"x": "a\nb", "Y": "x 2", "arr": "(1 'two three')", "m": "(k 'v w')", "mine": unlisted, "IFS": unlisted}
		case "fish":
			set = "set x 'a b' c; set -x Y 2"
			want = map[string]string{"x": "a b c", "Y": "x 2", "fish_greeting": unlisted}
		case "osh":
			set = "export Y=2"
			want = map[string]string{"Y": "x 2"}
		case "ysh":
			set = "setglobal ENV.Y = '2'"
			want = map[string]string{"Y": "x 2"}
		default:
			set = "a='it'\"'\"'s\ntwo = lines'; export b=2; export c"
			want = map[string]string{"a": "it's\ntwo = lines", "b": "x 2", "PS1": unlisted, "IFS": unlisted}
		}
		home := newHome(t, files{rcfile[shell]: rc})
		want["HOME"] = "x " + home
		h := startIn(t, shell, home)
		h.run(set + "\nfalse")
		if err := h.s.Variables(); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, v := range until(h, func(Variables) bool { return true }).Variables {
			if _, twice := got[v.Name]; twice {
				t.Errorf("%s is listed twice", v.Name)
			}
			got[v.Name] = v.Value
			if v.Exported {
				got[v.Name] = "x " + v.Value
			}
			if _, ok := want[v.Name]; strings.HasPrefix(v.Name, "__rc") || !ok && !v.Exported {
				t.Errorf("lists %s=%q", v.Name, v.Value)
			}
		}
		for name, value := range want {
			if got[name] != value {
				t.Errorf("%s: %q, want %q", name, got[name], value)
			}
		}
		h.check(step{cmd: echoStatus(shell), stdout: "1\r\n"}) // left alone
	})
}

// The variables a session is asked to watch are reported as they change.
func TestVars(t *testing.T) {
	const set, unset = `export VIRTUAL_ENV=/p/.venv; name="a b"`, `unset VIRTUAL_ENV`
	each(t, func(t *testing.T, shell string) {
		set, unset := set, unset
		switch shell {
		case "ysh":
			set, unset = `setglobal ENV.VIRTUAL_ENV = "/p/.venv"; setglobal ENV.name = "a b"`, `setglobal ENV.VIRTUAL_ENV = ""`
		case "fish":
			set, unset = `set -gx VIRTUAL_ENV /p/.venv; set -g name "a b"`, `set -e VIRTUAL_ENV`
		}
		h := startWith(t, Options{Shell: shell, Vars: []string{"VIRTUAL_ENV", "name"}})
		any := func(Vars) bool { return true }
		if e := until(h, any); e.Vars["VIRTUAL_ENV"] != "" || e.Vars["name"] != "" {
			t.Errorf("at the start: %v", e.Vars)
		}
		for _, c := range []struct{ cmd, venv, name string }{
			{set, "/p/.venv", "a b"},
			{unset, "", "a b"},
		} {
			// Its vars may come before its Exit, or after.
			h.log = nil
			h.run(c.cmd)
			if len(logged[Vars](h)) == 0 {
				until(h, any)
			}
			if e := logged[Vars](h)[0]; e.Vars["VIRTUAL_ENV"] != c.venv || e.Vars["name"] != c.name {
				t.Errorf("after %s: %v", c.cmd, e.Vars)
			}
			// Unchanged by the next, it isn't reported again.
			h.log = nil
			h.run("true")
			h.run("true") // by now, the last one's vars were read
			for _, e := range logged[Vars](h) {
				t.Errorf("reported unchanged: %v", e.Vars)
			}
		}
		h.check(step{cmd: `env | sed -n /^RAGGEDY_VARS=/p`}) // commands don't see it
	})
}

// A command reaches the shell whole, however long, and whatever is in it.
func TestCommandArrivesWhole(t *testing.T) {
	const weird = "it's \\ \"q\" $HOME `x` \x01\t é 世界 \\x41"
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		h.check(
			step{cmd: "echo " + strings.Repeat("x", 300_000) + " | wc -c | tr -d ' '", stdout: "300001\r\n"},
			step{cmd: "  \n\t\n"},
		)
		if shell != "fish" { // which has no here-documents
			h.check(step{cmd: "cat <<'EOF'\n" + weird + "\nEOF", stdout: weird + "\r\n"})
		}
	})
}
