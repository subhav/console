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

// eachSh runs a test with each plain sh there is, given its path.
func eachSh(t *testing.T, test func(t *testing.T, sh string)) {
	busybox, _ := exec.LookPath("busybox")
	dash, _ := exec.LookPath("dash")
	for name, path := range map[string]string{"ash": busybox, "dash": dash} {
		t.Run(name, func(t *testing.T) {
			if path == "" {
				t.Skip("no " + name)
			}
			sh := filepath.Join(t.TempDir(), name)
			if err := os.Symlink(path, sh); err != nil {
				t.Fatal(err)
			}
			test(t, sh)
		})
	}
}

func startSh(t *testing.T, sh string) (h *harness, home string) {
	t.Helper()
	home, _ = filepath.EvalSymlinks(t.TempDir())
	return startWith(t, Options{Shell: sh, Dir: home}), home
}

// What a command leaves for the next, as at a prompt, however it ends.
func TestShRun(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		h, _ := startSh(t, sh)
		if got := h.text(0); got != "" {
			t.Errorf("before commands %q", got)
		}
		for i, c := range []struct {
			cmd, stdout, stderr string // stderr: a substring
			code                int
		}{
			{"echo out; echo err >&2; false", "out\r\n", "err\n", 1},
			{"", "", "", 1},
			{"# nothing to run", "", "", 1},
			{"echo $?", "1\r\n", "", 0},
			{"[ -t 0 ] && [ -t 1 ] && [ ! -t 2 ] && echo yes; echo hi >/dev/tty", "yes\r\nhi\r\n", "", 0},
			{"foo=1; hi() { echo hi; }; alias yo='echo yo'; cd /; set -- a b", "", "", 0},
			{"echo $foo $(hi) $PWD $#", "1 hi / 2\r\n", "", 0},
			{"yo\necho two", "yo\r\ntwo\r\n", "", 0},
			{"cat <<'EOF'\nit's \\ \"q\" $HOME `x` \x01\t é\nEOF", "it's \\ \"q\" $HOME `x` \x01\t é\r\n", "", 0},
			{"echo no\nif then", "", "yntax error", 2}, // nothing runs
			{"echo no; (", "", "yntax error", 2},
			{"echo ${nope?gone}; echo no", "", "nope: gone", 2},
			{"echo $?", "2\r\n", "", 0},
			{"readonly r=1; r=2", "", "read only", 2},
			{"break", "", "", 0},
			{"exec >/dev/null 2>&1", "", "", 0},
			{"PS1='$ ' PS2='> '; echo still here", "still here\r\n", "", 0},
			{"set -x; echo traced", "traced\r\n", "+ echo traced\n", 0},
			{"set +x", "", "+ set +x\n", 0},
			{"echo " + strings.Repeat("y", 5000) + " | wc -c | tr -d ' '", "5001\r\n", "", 0},
			{"echo end >&7 || true", "", "ad file descriptor", 0}, // our pipes aren't the command's
		} {
			e, out := h.run(i+1, c.cmd), h.out[i+1]
			if out["stdout"] != c.stdout || !strings.Contains(out["stderr"], c.stderr) || c.stderr == "" && c.code != 2 && out["stderr"] != "" || e.Code != c.code {
				t.Errorf("%.60q: %d %q, want %d %q %q", c.cmd, e.Code, out, c.code, c.stdout, c.stderr)
			}
		}
		h.s.Run(40, "exit 3")
		if e := h.until(func(e Event) bool { return e.Kind == Closed }); e.Code != 3 {
			t.Errorf("exit: %d", e.Code)
		}
	})
}

func TestShInterrupt(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		h, _ := startSh(t, sh)
		for i, cmd := range []string{
			"sleep 5; echo after",
			"while :; do :; done; echo after", // sh itself gets SIGINT
			"read x; echo after",
			"PS1=no; for i in 1 2; do sleep 5; done; echo after",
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
	})
}

// The startup files are a login shell's, and an error in one is only its own.
func TestShStartup(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		home := t.TempDir()
		os.WriteFile(home+"/.profile", []byte("export ENV=$HOME/.shinit FROM=profile\necho loaded\nPS1='MY$ '\n${nope?gone}\n"), 0o644)
		os.WriteFile(home+"/.shinit", []byte("alias yo='echo yo'\n"), 0o644)
		h := startWith(t, Options{Shell: sh, Dir: home})
		if h.run(1, "yo $FROM"); h.text(1) != "yo profile\r\n" {
			t.Errorf("%q", h.out[1])
		}
		if got := h.text(0); !strings.Contains(got, "loaded") || strings.Contains(got, "MY$ MY$") {
			t.Errorf("startup output %q", got)
		}
	})
}

func TestShMove(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		h, home := startSh(t, sh)
		testMove(t, h, home)
	})
}

func TestShGoTo(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		h, home := startSh(t, sh)
		testGoTo(t, h, home)
	})
}

func TestShUnread(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) { h, _ := startSh(t, sh); testUnread(t, h) })
}

func TestShSuspend(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) { h, _ := startSh(t, sh); testSuspend(t, h) })
}

func TestShEOF(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) { h, _ := startSh(t, sh); testEOF(t, h) })
}

func TestShModesReset(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		home := t.TempDir()
		os.WriteFile(home+"/.profile", []byte("stty -echoctl\n"), 0o644)
		testModesReset(t, startWith(t, Options{Shell: sh, Dir: home}))
	})
}

func TestShVariables(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		h, _ := startSh(t, sh)
		h.run(1, "a='it'\"'\"'s\ntwo = lines'; export b=2; export c")
		h.s.Variables()
		got := map[string]Variable{}
		for _, v := range h.until(func(e Event) bool { return e.Kind == Variables }).Variables {
			got[v.Name] = v
		}
		if got["a"].Value != "it's\ntwo = lines" || got["a"].Exported || got["b"].Value != "2" || !got["b"].Exported || !got["PATH"].Exported {
			t.Errorf("%+v", got)
		}
		for name := range got {
			if strings.HasPrefix(name, "__rc") || name == "PS1" || name == "IFS" {
				t.Errorf("has %s", name)
			}
		}
	})
}

func TestShVars(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		h := startWith(t, Options{Shell: sh, Dir: t.TempDir(), Vars: []string{"VIRTUAL_ENV", "X"}})
		h.s.Run(1, "VIRTUAL_ENV='/a b'")
		h.until(func(e Event) bool { return e.Kind == Vars && e.Vars["VIRTUAL_ENV"] == "/a b" && e.Vars["X"] == "" })
	})
}

func TestShHistoryAndCompletion(t *testing.T) {
	eachSh(t, func(t *testing.T, sh string) {
		home := t.TempDir()
		os.WriteFile(home+"/.profile", []byte("HISTFILE=~/hist\n"), 0o644)
		os.WriteFile(home+"/hist", []byte("from last time\n"), 0o644)
		os.MkdirAll(home+"/my dir/in", 0o755)
		os.WriteFile(home+"/my file", nil, 0o644)
		os.WriteFile(home+"/.hidden", nil, 0o644)
		h := startWith(t, Options{Shell: sh, Dir: home})
		h.run(1, "echo hi")
		h.s.History()
		if e := h.until(func(e Event) bool { return e.Kind == History }); !slices.Equal(e.Entries, []string{"from last time", "echo hi"}) {
			t.Errorf("history %q", e.Entries)
		}
		for i, c := range []struct{ before, want string }{
			{"cat my", `my\ dir/ my\ file`},
			{"cat 'my", `'my dir/ 'my file'`},
			{"cat ~/my\\ d", `~/my\ dir/`},
			{"cat my\\ dir/", `my\ dir/in/`},
			{"ls; mkdi", "mkdir"},
			{"unali", "unalias"},
			{"cat nosuch/", ""},
		} {
			h.s.Complete(i+1, 0, c.before)
			e := h.until(func(e Event) bool { return e.Kind == Completions && e.Req == i+1 })
			var got []string
			for _, item := range e.Items {
				got = append(got, item.Insert)
			}
			if strings.Join(got, " ") != c.want {
				t.Errorf("%q: %q, want %q", c.before, got, c.want)
			}
		}
	})
}
