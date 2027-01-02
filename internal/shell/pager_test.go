//go:build unix

package shell

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/raggedy/console/internal/pager"
)

func startPaged(t *testing.T, shell string) *harness {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return startWith(t, Options{Shell: shell, Rows: 10, Pager: exe})
}

func seq(from, to int) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&b, "%d\r\n", i) // through the terminal
	}
	return b.String()
}

// pager waits for a command's pager to be in a state, if it hasn't been.
func (h *harness) pager(id int, state string) {
	h.t.Helper()
	is := func(e Pager) bool { return e.ID == id && e.State == state }
	if !seen(h, is) {
		until(h, is)
	}
}

// pagerAfter waits for a command's pager to be in a state, having read lines.
func (h *harness) pagerAfter(id int, state string, lines int) {
	h.t.Helper()
	if e := until(h, func(e Pager) bool { return e.ID == id && e.State == state }); e.Lines != lines {
		h.t.Errorf("%s after %d lines, want %d", state, e.Lines, lines)
	}
}

// paged checks what a command has paged.
func (h *harness) paged(id int, want string) {
	h.t.Helper()
	// A Mac's terminal writes a \r again if its queue was full just after it.
	if got := strings.ReplaceAll(h.out[id]["pager"], "\r\r\n", "\r\n"); got != want {
		h.t.Errorf("paged %q, want %q; stderr %q", got, want, h.out[id]["stderr"])
	}
}

// noExit fails if command id finishes within a moment.
func (h *harness) noExit(id int) {
	h.t.Helper()
	timeout := time.After(300 * time.Millisecond)
	for {
		select {
		case e := <-h.s.Events():
			h.got(e)
			if e, ok := e.(Exit); ok && e.ID == id {
				h.t.Fatalf("command %d finished; events %+v", id, h.log)
			}
		case <-timeout:
			return
		}
	}
}

func TestPagerReadsAsWanted(t *testing.T) {
	h := startPaged(t, "bash")
	id := h.begin(`seq 1000000 | sh -c "$PAGER"; echo after $?`)
	h.pager(id, "open")
	// Three screens of 10 rows at first, then seq waits.
	h.pagerAfter(id, "paused", 30)
	h.noExit(id)
	h.paged(id, seq(1, 30))
	h.s.PagerMore(id, 20)
	h.pagerAfter(id, "paused", 50)
	h.paged(id, seq(1, 50))
	// Closing ends seq, as quitting less would, and the command goes on.
	h.s.PagerClose(id)
	h.pager(id, "closed")
	if e := h.exit(id); e.stdout != "after 0\r\n" {
		t.Errorf("%+v", e)
	}
}

func TestPagerShortOutput(t *testing.T) {
	h := startPaged(t, "bash")
	id := h.run(`seq 5 | sh -c "$PAGER"`).ID
	h.paged(id, seq(1, 5))
	h.pager(id, "end")
}

// $PAGER is a plain path, which fish, splitting no variables, can run too.
func TestFishPager(t *testing.T) {
	h := startPaged(t, "fish")
	id := h.run(`seq 5 | $PAGER`).ID
	h.paged(id, seq(1, 5))
}

// Once the program has ended, there's nothing left to hold up: all of its output
// is read, and the next command doesn't cut it short.
func TestPagerReadsWhatEnded(t *testing.T) {
	h := startPaged(t, "bash")
	id := h.run(`seq 2000 | sh -c "$PAGER"`).ID
	h.alive()
	h.pager(id, "end")
	h.paged(id, seq(1, 2000))
}

func TestPagerOutsideCommandPrints(t *testing.T) {
	h := startPaged(t, "bash")
	// A pager started in the background, once its command has finished,
	// isn't anyone's: it prints like cat.
	h.run(`(sleep 0.3; echo late | sh -c "$PAGER") &`)
	until(h, func(e Output) bool { return strings.Contains(e.Data, "late") })
	if seen(h, func(Pager) bool { return true }) {
		t.Error("pager event for output outside a command")
	}
}

func TestPagerSearch(t *testing.T) {
	h := startPaged(t, "bash")
	id := h.begin(`{ seq 1000; echo needle; seq 100000; } | sh -c "$PAGER"`)
	h.pager(id, "paused")
	h.s.PagerSearch(id, "needle")
	h.pagerAfter(id, "found", 1001)
	// Then a screen more (10 rows), and it waits again.
	h.pagerAfter(id, "paused", 1011)
	h.s.PagerSearch(id, "absent")
	h.pager(id, "notfound")
	// Searching read to the end, so the command may have exited already.
	if !seen(h, func(e Exit) bool { return e.ID == id }) {
		h.s.PagerClose(id)
		h.exit(id)
	}
}

func TestInterruptWhilePaged(t *testing.T) {
	h := startPaged(t, "bash")
	id := h.begin(`seq 1000000 | sh -c "$PAGER"`)
	h.pager(id, "paused")
	h.noExit(id)
	// ^C ends the command, and what it left unread goes.
	if err := h.s.Interrupt(id); err != nil {
		t.Fatal(err)
	}
	h.exit(id)
	h.pager(id, "closed")
}

func TestProgramPagesItself(t *testing.T) {
	h := startPaged(t, "bash")
	// Any program can mark its output as paged, without a pid to signal.
	id := h.begin(`printf '\e]6973;page\a'; seq 1000000; printf '\e]6973;page-end\a'; echo after`)
	h.pager(id, "paused")
	h.noExit(id)
	// Closed, the rest is discarded, and the command goes on.
	h.s.PagerClose(id)
	if e := h.exit(id); e.stdout != "after\r\n" {
		t.Errorf("%+v", e)
	}
}

func TestPagerCloseSignalsOnlyTheForeground(t *testing.T) {
	h := startPaged(t, "bash")
	// A marker naming a process outside the running command, here a
	// background job: closing doesn't signal it.
	id := h.begin(`sleep 30 & bg=$!; printf '\e]6973;page;%d\a' $bg; seq 1000000`)
	h.pager(id, "paused")
	h.s.PagerClose(id)
	h.exit(id)
	h.check(step{cmd: `kill -0 $bg && echo alive`, stdout: "alive\r\n"})
}

func TestPagerIntoFileCopies(t *testing.T) {
	h := startPaged(t, "bash")
	e := h.run(`seq 3 | sh -c "$PAGER" > f; od -c f | head -2`)
	if seen(h, func(Pager) bool { return true }) {
		t.Error("pager event for output into a file")
	}
	if strings.Contains(e.stdout, "033") || !strings.Contains(e.stdout, `1  \n   2  \n   3  \n`) {
		t.Errorf("file %+v", e)
	}
}

// The pager is a copy where it can't be a link: across file systems.
func TestLinkOrCopy(t *testing.T) {
	for _, dir := range []string{t.TempDir(), "/dev/shm"} {
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		dst, err := os.MkdirTemp(dir, "linkorcopy-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dst)
		src := filepath.Join(t.TempDir(), "program")
		os.WriteFile(src, []byte("#!/bin/sh\necho ran\n"), 0o755)
		path := filepath.Join(dst, pager.Name)
		if err := linkOrCopy(src, path); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(path).Output(); err != nil || string(out) != "ran\n" {
			t.Errorf("in %s: %q, %v", dir, out, err)
		}
	}
}

// A command run as another user can run it too.
func TestPagerOtherUser(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root, to su")
	}
	h := startPaged(t, "bash")
	e := h.run(`su nobody -s /bin/sh -c 'id -un; echo paged | $PAGER'`)
	if paged := h.out[e.ID]["pager"]; !strings.Contains(paged, "paged") || e.stderr != "" {
		t.Errorf("paged %q, stderr %q", paged, e.stderr)
	}
}
