//go:build unix

package shell

import (
	"strings"
	"testing"
	"time"
)

// An interrupted command does no more, whether it's PowerShell itself or a
// program that runs.
func TestPowerShellInterrupt(t *testing.T) {
	h := start(t, "pwsh")
	for _, cmd := range []string{
		"while ($true) { }; 'after'",
		"Start-Sleep 5; 'after'",
		"/bin/sleep 5; 'after'",
		"function f { /bin/sleep 5; 'after' }; f; 'after'",
	} {
		id := h.begin(cmd)
		time.Sleep(200 * time.Millisecond)
		h.s.Interrupt(id)
		if e := h.exit(id); e.Code != 130 || strings.Contains(e.stdout, "after") {
			t.Errorf("%q: %+v", cmd, e)
		}
	}
	id := h.begin("while ($true) { /bin/sleep 1 }")
	time.Sleep(200 * time.Millisecond)
	h.s.Stop(id)
	h.exit(id)
	h.alive()
}

// ^C as commands end, and many of them, loses no request.
func TestPowerShellInterruptAnytime(t *testing.T) {
	h := start(t, "pwsh")
	for range 200 {
		id := h.begin("$x = 1")
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range 5 {
				h.s.Interrupt(id)
				time.Sleep(time.Duration(id%10) * 200 * time.Microsecond)
			}
		}()
		h.exit(id)
		<-done
	}
	h.alive()
}

func TestPowerShellVariables(t *testing.T) {
	home := newHome(t, files{rcfile["pwsh"]: "$mine = 1\n"})
	h := startWith(t, Options{Shell: "pwsh", Dir: home, Vars: []string{"VIRTUAL_ENV"}})
	h.run("$x = \"a\nb\"; $list = 1, 'two'; $env:VIRTUAL_ENV = '/p/.venv'")
	until(h, func(e Vars) bool { return e.Vars["VIRTUAL_ENV"] == "/p/.venv" })
	if err := h.s.Variables(); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range until(h, func(Variables) bool { return true }).Variables {
		got[v.Name] = v.Value
		if strings.HasPrefix(v.Name, "RAGGEDY") || !v.Exported && v.Name != "x" && v.Name != "list" {
			t.Errorf("lists %s=%q", v.Name, v.Value)
		}
	}
	if got["HOME"] != home || got["x"] != "a\nb" || got["list"] != "1 two" {
		t.Errorf("variables %q", got)
	}
}

// A command reaches the shell whole, however long, and whatever is in it.
func TestPowerShellCommandArrivesWhole(t *testing.T) {
	const weird = "it''s \\ \"q\" $HOME `x` \x01\t é 世界 \\x41"
	h := start(t, "pwsh")
	h.check(
		step{cmd: "'" + strings.Repeat("x", 300_000) + "'.Length", stdout: "300000\r\n"},
		step{cmd: "  \n\t\n"},
		step{cmd: "'" + weird + "'", stdout: strings.ReplaceAll(weird, "''", "'") + "\r\n"},
	)
}

// What PowerShell runs by itself isn't reading keys, though .NET has the
// terminal as if it was.
func TestPowerShellMode(t *testing.T) {
	h := start(t, "pwsh")
	h.run("Start-Sleep 1")
	if seen(h, readsKeys) {
		t.Errorf("reads keys: %+v", logged[Mode](h))
	}
}
