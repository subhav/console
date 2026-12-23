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

// startOils starts osh or ysh with home as $HOME and rc as its startup file.
func startOils(t *testing.T, kind, home, rc string) *harness {
	t.Helper()
	if _, err := exec.LookPath(kind); err != nil {
		t.Skip("no " + kind)
	}
	os.MkdirAll(home+"/.config/oils", 0o755)
	if err := os.WriteFile(home+"/.config/oils/"+kind+"rc", []byte(rc), 0o644); err != nil {
		t.Fatal(err)
	}
	return startWith(t, Options{Shell: kind, Dir: home})
}

func eachOils(t *testing.T, test func(t *testing.T, kind string)) {
	for _, kind := range []string{"osh", "ysh"} {
		t.Run(kind, func(t *testing.T) { test(t, kind) })
	}
}

func TestOilsRun(t *testing.T) {
	eachOils(t, func(t *testing.T, kind string) {
		h := startOils(t, kind, t.TempDir(), "echo starting\n")
		if e := h.run(1, "echo out; echo err >&2; sh -c 'exit 3'"); e.Code != 3 || h.text(1) != "out\r\n" || !strings.HasPrefix(h.out[1]["stderr"], "err\n") {
			t.Errorf("%+v %q", e, h.out[1])
		}
		if h.run(2, "echo $?"); h.text(2) != "3\r\n" {
			t.Errorf("$? %q", h.text(2))
		}
		// Headless, a syntax error leaves $? as it was.
		if h.run(3, "echo $(nope"); h.out[3]["stderr"] == "" {
			t.Errorf("malformed: %q", h.out[3])
		}
		if h.run(4, "test -t 0 && test -t 1 && echo tty >/dev/tty"); h.text(4) != "tty\r\n" {
			t.Errorf("terminal: %q", h.text(4))
		}
		if h.text(0) != "starting\r\n" {
			t.Errorf("startup files said %q", h.text(0))
		}
	})
}

func TestOilsCarriesOver(t *testing.T) {
	h := startOils(t, "osh", t.TempDir(), "")
	long := "echo " + strings.Repeat("x", 300_000) + " | wc -c"
	for i, c := range []struct {
		cmd, want string
		code      int
	}{
		{"(exit 3)", "", 3},
		{"# nothing to run", "", 3},
		{"echo $?", "3\r\n", 0},
		{"declare foo=1; bar=2; hi() { echo hi; }; cd /", "", 0},
		{"echo $foo $bar $(hi) $PWD", "1 2 hi /\r\n", 0},
		{"echo one\necho two", "one\r\ntwo\r\n", 0},
		{"return 4", "", 4},
		{"echo $?", "4\r\n", 0},
		{long, "300001\r\n", 0},
	} {
		if e := h.run(i+1, c.cmd); h.text(i+1) != c.want || e.Code != c.code {
			t.Errorf("%.80q: %d %q, want %d %q", c.cmd, e.Code, h.text(i+1), c.code, c.want)
		}
	}
}

func TestOilsInterrupt(t *testing.T) {
	commands := map[string][]string{
		"osh": {
			"sleep 5; echo after",
			"while true; do true; done; echo after",
			"read x; echo after",
			"f() { sleep 5; echo after; }; f; echo after",
			"x=$(sleep 5; echo no); echo after",
		},
		"ysh": {
			"sleep 5; echo after",
			"while (true) { true }; echo after",
			"proc f { sleep 5; echo after }; f; echo after",
		},
	}
	eachOils(t, func(t *testing.T, kind string) {
		h := startOils(t, kind, t.TempDir(), "")
		for i, cmd := range commands[kind] {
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

// ^C as commands end, and many of them, leaves the shell running: osh exits
// if it gets one while it waits for what's next.
func TestOilsInterruptAnytime(t *testing.T) {
	h := startOils(t, "osh", t.TempDir(), "")
	for id := 1; id <= 300; id++ {
		h.s.Run(id, "true")
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range 5 {
				h.s.Interrupt(id)
				time.Sleep(time.Duration(id%10) * 20 * time.Microsecond)
			}
		}()
		h.until(func(e Event) bool { return e.Kind == Exit && e.ID == id })
		<-done
	}
	if e := h.run(1000, "echo alive"); e.Code != 0 || h.text(1000) != "alive\r\n" {
		t.Errorf("%+v %q", e, h.text(1000))
	}
}

// What ignores ^C is killed, as for shells with jobs.
func TestOilsStop(t *testing.T) {
	h := startOils(t, "osh", t.TempDir(), "")
	h.s.Run(1, "(while true; do true; done)")
	time.Sleep(100 * time.Millisecond)
	h.s.Stop(1)
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	h.run(2, "echo alive")
}

func TestOilsExit(t *testing.T) {
	eachOils(t, func(t *testing.T, kind string) {
		h := startOils(t, kind, t.TempDir(), "")
		h.s.Run(1, "exit 3")
		if e := h.until(func(e Event) bool { return e.Kind == Closed }); e.Code != 3 {
			t.Errorf("code %d", e.Code)
		}
	})
}

func TestOilsEOF(t *testing.T) {
	eachOils(t, func(t *testing.T, kind string) { testEOF(t, startOils(t, kind, t.TempDir(), "")) })
}

func TestOilsMove(t *testing.T) {
	eachOils(t, func(t *testing.T, kind string) {
		home, _ := filepath.EvalSymlinks(t.TempDir())
		testMove(t, startOils(t, kind, home, ""), home)
	})
}

func TestOilsHistory(t *testing.T) {
	eachOils(t, func(t *testing.T, kind string) {
		home := t.TempDir()
		file := home + "/.local/share/oils/" + kind + "_history"
		os.MkdirAll(filepath.Dir(file), 0o755)
		os.WriteFile(file, []byte("before\n"), 0o600)
		h := startOils(t, kind, home, "")
		h.run(1, "echo one")
		h.run(2, "echo two\necho three")
		h.run(3, " echo secret")
		h.s.History()
		e := h.until(func(e Event) bool { return e.Kind == History })
		if want := []string{"before", "echo one", "echo two\necho three"}; !slices.Equal(e.Entries, want) {
			t.Errorf("history %q, want %q", e.Entries, want)
		}
		if b, _ := os.ReadFile(file); string(b) != "before\necho one\necho two\necho three\n" {
			t.Errorf("saved %q", b)
		}
	})
}

func TestOilsComplete(t *testing.T) {
	eachOils(t, func(t *testing.T, kind string) {
		home := t.TempDir()
		os.MkdirAll(home+"/my dir/sub", 0o755)
		os.WriteFile(home+"/my file", nil, 0o644)
		h := startOils(t, kind, home, "")
		for i, c := range []struct {
			line, word string
			want       Completion
		}{
			{"ls my", "my", Completion{Label: "my dir/", Insert: `my\ dir/`, NoSpace: true}},
			{"ls my", "my", Completion{Label: "my file", Insert: `my\ file`}},
			{"ls ~/my", "~/my", Completion{Label: "my file", Insert: home + `/my\ file`}},
			{"echo x; ls my", "my", Completion{Label: "my file", Insert: `my\ file`}},
			{"compexpo", "compexpo", Completion{Label: "compexport", Insert: "compexport"}},
			{"ls it's", "it's", Completion{}},
		} {
			h.s.Complete(i, 0, c.line)
			e := h.until(func(e Event) bool { return e.Kind == Completions && e.Req == i })
			if e.Word != c.word || c.want != (Completion{}) && !slices.Contains(e.Items, c.want) {
				t.Errorf("%q: %q %+v, want %+v", c.line, e.Word, e.Items, c.want)
			}
		}
		if h.run(50, "echo ok"); h.text(50) != "ok\r\n" || h.text(0) != "" {
			t.Errorf("after completing: %v", h.out)
		}
	})
}

func TestOilsGoTo(t *testing.T) {
	eachOils(t, func(t *testing.T, kind string) {
		home, _ := filepath.EvalSymlinks(t.TempDir())
		testGoTo(t, startOils(t, kind, home, ""), home)
	})
}

func TestOilsVariables(t *testing.T) {
	eachOils(t, func(t *testing.T, kind string) {
		home := t.TempDir()
		set := map[string]string{"osh": "export Y=2", "ysh": "setglobal ENV.Y = '2'"}[kind]
		testVariables(t, startOils(t, kind, home, ""), []string{set},
			map[string]string{"Y": "x 2", "HOME": "x " + home})
	})
}
