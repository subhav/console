package shell

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The shell, as it is with bash.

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
	want("another command", h.s.Run(100, "true"), ErrBusy)
	if e := h.exit(id); e.stdout != "hi\r\n" {
		t.Errorf("%+v", e)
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
