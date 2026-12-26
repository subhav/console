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

// The shell, as it is with bash.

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

// What a shell refuses, by when it's asked.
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

	running := h.begin("sleep 5")
	h.job(running, "sleep")
	want("completing a command line while one runs", h.s.Complete(101, "ec"), ErrBusy)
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

// Closing a shell ends what it started, running in the background or the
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
		t.Error("a background job outlived the shell")
	}
	if alive(fg) {
		t.Error("the running command outlived the shell")
	}
	if !alive(kept) {
		t.Error("nohup didn't keep its program")
	}
}
