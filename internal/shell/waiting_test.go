package shell

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// waited runs a command for a while, and reports whether it was ever said to
// wait for a line, and whether it still was.
func waited(t *testing.T, command string, d time.Duration) (ever, last bool) {
	h := start(t)
	if err := h.s.Run(1, command); err != nil {
		t.Fatal(err)
	}
	timeout := time.After(d)
	for {
		select {
		case e := <-h.s.Events():
			switch e := e.(type) {
			case Mode:
				last = e.Waiting
				ever = ever || last
			case Exit:
				return ever, false
			}
		case <-timeout:
			return ever, last
		}
	}
}

// needReadline skips a test of a program that reads lines with readline, which
// is only known on Linux (readline.InUse); a Mac's own have libedit.
func needReadline(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("whether a program has readline isn't known here")
	}
}

// A program that waits for a line is told from one that's only quiet.
func TestWaiting(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only a guess there")
	}
	for command, want := range map[string]bool{
		`read -p "Name: " x`:                        true,
		`read -s -p "Password: " x`:                 true,
		`cat | tr a b`:                              true,
		`printf "Working... "; sleep .3; read x`:    true,
		`printf "Working... "; sleep 5`:             false,
		`stty -echo; sleep 5`:                       false,
		`printf "Working... "; while :; do :; done`: false,
		`while :; do printf .; sleep .1; done`:      false,
		`read -n1 x`:                                false, // for a key
		`sleep 5 | cat`:                             false,
		`printf abc > f; tail -f f`:                 false,
		`for i in 1 2 3; do echo $i; done | while read x; do sleep 1; done`: false,
	} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			if ever, last := waited(t, command, time.Second); last != want || ever != want {
				t.Errorf("waiting: ever %v, at last %v; want %v", ever, last, want)
			}
		})
	}
}

// Tab with nothing to complete, or with more than a screenful, shows nothing
// and leaves the program's prompt as it was.
func TestCompletionShowsNothing(t *testing.T) {
	needReadline(t)
	for command, some := range map[string]bool{"sqlite3": false, "bc -q": false, "gdb -q": true} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			if _, err := exec.LookPath(strings.Fields(command)[0]); err != nil {
				t.Skip(err)
			}
			h := start(t)
			if err := h.s.Run(1, command); err != nil {
				t.Fatal(err)
			}
			until(h, func(e Mode) bool { return e.LineEditor })
			time.Sleep(200 * time.Millisecond)
			before := len(h.log)
			asked := time.Now()
			// Longer than the terminal is wide.
			if err := h.s.Complete(2, 1, strings.Repeat("xyz ", 40)); err != nil {
				t.Fatal(err)
			}
			until(h, func(Completions) bool { return true })
			if err := h.s.Complete(1, 1, ""); err != nil {
				t.Fatal(err)
			}
			got := until(h, func(Completions) bool { return true })
			if (len(got.Items) > 0) != some {
				t.Errorf("%d completions", len(got.Items))
			}
			if d := time.Since(asked); d > time.Second {
				t.Errorf("answered after %v", d)
			}
			for _, e := range h.log[before:] {
				if e, ok := e.(Output); ok {
					t.Errorf("shown: %q", e.Data)
				}
			}
		})
	}
}

// A prompt comes after what the program wrote before it, whichever is on stderr.
func TestPromptAfterOutput(t *testing.T) {
	for _, command := range []string{
		`for i in $(seq 40); do echo "line $i"; read -t .02 -p "prompt $i: " x; done`,
		`for i in $(seq 40); do echo "line $i" >&2; printf "prompt $i: "; read -t .02 x; done`,
	} {
		promptsAfterOutput(t, command)
	}
}

func promptsAfterOutput(t *testing.T, command string) {
	h := start(t)
	if err := h.s.Run(1, command); err != nil {
		t.Fatal(err)
	}
	until(h, func(e Exit) bool { return e.ID == 1 })
	last := ""
	for _, e := range logged[Output](h) {
		if e.ID != 1 {
			continue
		}
		if n, ok := strings.CutPrefix(e.Data, "prompt "); ok && last != "line "+strings.TrimSuffix(n, ": ") {
			t.Errorf("%q came after %q", e.Data, last)
		}
		last = strings.TrimRight(e.Data, "\r\n")
	}
}
