package shell

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raggedy/console/internal/conpty"
)

// Windows' shells. Their startup files and history aren't moved by a variable, so
// these tests, which would use the user's, are for GitHub's machines
// (cmd/conptyprobe/test.sh).

func runKeeper() {
	if conpty.KeeperInvoked() {
		os.Exit(conpty.KeeperMain())
	}
	conpty.Dir = os.Getenv("CONPTY_DIR")
}

func testEnv(home string) []string { return append(os.Environ(), "HOME="+home) }

const transcripts = "testdata/windows/*.txt"

var rcfile = map[string]string{
	"bash": ".profile",
	"zsh":  ".zshrc",
	"fish": ".config/fish/config.fish",
}

func each(t *testing.T, test func(t *testing.T, shell string), shells ...string) {
	if conpty.Dir == "" {
		t.Skip("no $CONPTY_DIR")
	}
	if len(shells) == 0 {
		shells = []string{"pwsh", "powershell"}
	}
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			test(t, shell)
		})
	}
}

// An interrupted command does no more, whether it's PowerShell itself or a
// program that runs.
func TestInterrupt(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		h.run("$null") // it loses a ^C that comes as a command starts, longest the first
		for _, cmd := range []string{
			"while ($true) { }; 'after'",
			"Start-Sleep 5; 'after'",
			"ping -n 9 127.0.0.1; 'after'",
			"$x = Read-Host Name; 'after'",
		} {
			id := h.begin(cmd)
			time.Sleep(500 * time.Millisecond)
			h.s.Interrupt(id)
			if e := h.exit(id); e.Code != 130 || strings.Contains(e.stdout, "after") {
				t.Errorf("%q: %+v", cmd, e)
			}
		}
		h.check(step{cmd: "'alive'", stdout: "alive\r\n"})
	})
}

// A program that takes no notice of ^C is ended, but not the shell.
func TestStop(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		id := h.begin(shell + " -NoProfile -Command '[Console]::TreatControlCAsInput = $true; Start-Sleep 60'")
		h.job(id, shell)
		time.Sleep(time.Second)
		h.s.Stop(id)
		if e := h.exit(id); e.Code == 0 {
			t.Errorf("%+v", e)
		}
		h.check(step{cmd: "'alive'", stdout: "alive\r\n"})
	})
}

// A program is known to wait for a line, and to read keys.
func TestReads(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		id := h.begin(`cmd /v /c "set /p NAME=Name: & echo hi !NAME!"`)
		h.mode(id, func(m Mode) bool { return m.Waiting })
		h.input(id, "Ann\n")
		if e := h.exit(id); e.stdout != "Name: hi Ann\r\n" {
			t.Errorf("%+v", e)
		}
		id = h.begin("cmd /c pause; 'after'")
		h.mode(id, readsKeys)
		h.input(id, "x")
		if e := h.exit(id); !strings.HasSuffix(e.stdout, "\r\nafter\r\n") {
			t.Errorf("%+v", e)
		}
		for _, cmd := range []string{"Start-Sleep 1", "1..3000"} { // or asks the console for much else
			id = h.begin(cmd)
			h.exit(id)
			if m := logged[Mode](h); len(m) > 0 && m[len(m)-1].ID == id {
				t.Errorf("%s, and reads: %+v", cmd, m)
			}
		}
	})
}

// Nothing the console asks or is answered gets among what programs write.
func TestManyLines(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		e := h.run("1..3000; cmd /c 'for /l %i in (1,1,500) do @echo %i'")
		var want strings.Builder
		for _, n := range []int{3000, 500} {
			for i := range n {
				fmt.Fprintf(&want, "%d\r\n", i+1)
			}
		}
		if e.stdout != want.String() {
			t.Errorf("%d bytes, want %d: %.300q", len(e.stdout), want.Len(), e.stdout)
		}
	})
}

func TestVariablesAndHistory(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := startWith(t, Options{Shell: shell, Vars: []string{"VIRTUAL_ENV"}})
		h.run("$x = 'é'; $env:VIRTUAL_ENV = 'C:\\p'")
		told(h, func(e Vars) bool { return e.Vars["VIRTUAL_ENV"] == `C:\p` })
		h.s.Variables()
		vars := until(h, func(Variables) bool { return true }).Variables
		if !slices.ContainsFunc(vars, func(v Variable) bool { return v.Name == "x" && v.Value == "é" }) {
			t.Errorf("no x among %+v", vars)
		}
		for _, v := range vars {
			if strings.HasPrefix(v.Name, "RAGGEDY") {
				t.Errorf("lists %s", v.Name)
			}
		}
		h.s.History()
		if got := until(h, func(History) bool { return true }).Entries; len(got) == 0 || got[len(got)-1] != "$x = 'é'; $env:VIRTUAL_ENV = 'C:\\p'" {
			t.Errorf("history %q", got)
		}
	})
}

func TestPagerAndBrowser(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		h := startWith(t, Options{Shell: shell, Rows: 10, Pager: exe, Browser: exe})
		id := h.begin("1..100000 | & $env:PAGER; 'after'")
		until(h, func(e Pager) bool { return e.ID == id && e.State == "paused" })
		h.s.PagerClose(id)
		if e := h.exit(id); !strings.Contains(e.stdout, "after") {
			t.Errorf("%+v", e.Exit)
		}
		// git runs it by its own sh.
		id = h.begin("git --version > $null; git -c core.pager= -p help -a; 'after'")
		until(h, func(e Pager) bool { return e.ID == id && e.State == "open" })
		h.s.PagerClose(id)
		h.exit(id)
		h.run("& $env:BROWSER 'https://example.com/a?b=c'")
		if !seen(h, func(e Browse) bool { return e.ID == h.last && e.URL == "https://example.com/a?b=c" }) {
			t.Errorf("no Browse event: %+v", h.out[h.last])
		}
	})
}

// The shell ends with its console, whatever runs there.
func TestClose(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		id := h.begin("ping -n 60 127.0.0.1")
		h.job(id, "PING")
		go func() { // ping has last words
			for range h.s.Events() {
			}
		}()
		began := time.Now()
		h.s.Close()
		if d := time.Since(began); d > 1500*time.Millisecond {
			t.Errorf("took %v", d)
		}
	})
}
