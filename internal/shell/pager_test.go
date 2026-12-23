package shell

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/raggedy/console/internal/browse"
	"github.com/raggedy/console/internal/pager"
)

// The test binary is also the pager and browser its sessions use.
func TestMain(m *testing.M) {
	if pager.Invoked() {
		os.Exit(pager.Main())
	}
	if browse.Invoked() {
		os.Exit(browse.Main(os.Args))
	}
	os.Exit(m.Run())
}

func startPaged(t *testing.T) *harness {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return startWith(t, Options{Dir: t.TempDir(), Rows: 10, Pager: exe})
}

func seq(from, to int) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&b, "%d\r\n", i) // through the terminal
	}
	return b.String()
}

func pagerState(id int, state string) func(Event) bool {
	return func(e Event) bool { return e.Kind == Pager && e.ID == id && e.State == state }
}

// noExit fails if command id finishes within a moment.
func (h *harness) noExit(id int) {
	h.t.Helper()
	timeout := time.After(300 * time.Millisecond)
	for {
		select {
		case e := <-h.s.Events():
			h.log = append(h.log, e)
			if e.Kind == Output {
				if h.out[e.ID] == nil {
					h.out[e.ID] = map[string]string{}
				}
				h.out[e.ID][e.Stream] += e.Data
			}
			if e.Kind == Exit && e.ID == id {
				h.t.Fatalf("command %d finished; events %+v", id, h.log)
			}
		case <-timeout:
			return
		}
	}
}

func TestPagerReadsAsWanted(t *testing.T) {
	h := startPaged(t)
	if err := h.s.Run(1, `seq 1000000 | sh -c "$PAGER"; echo after $?`); err != nil {
		t.Fatal(err)
	}
	h.until(pagerState(1, "open"))
	// Three screens of 10 rows at first, then seq waits.
	if e := h.until(pagerState(1, "paused")); e.Lines != 30 {
		t.Errorf("paused after %d lines, want 30", e.Lines)
	}
	h.noExit(1)
	if got := h.out[1]["pager"]; got != seq(1, 30) {
		t.Errorf("paged output %q", got)
	}
	h.s.PagerMore(1, 20)
	if e := h.until(pagerState(1, "paused")); e.Lines != 50 {
		t.Errorf("paused after %d lines, want 50", e.Lines)
	}
	if got := h.out[1]["pager"]; got != seq(1, 50) {
		t.Errorf("paged output %q", got)
	}
	// Closing ends seq, as quitting less would, and the command goes on.
	h.s.PagerClose(1)
	h.until(pagerState(1, "closed"))
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.out[1]["stdout"]; got != "after 0\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestPagerShortOutput(t *testing.T) {
	h := startPaged(t)
	h.run(1, `seq 5 | sh -c "$PAGER"`)
	if got := h.out[1]["pager"]; got != seq(1, 5) {
		t.Errorf("paged output %q", got)
	}
	if !h.seen(pagerState(1, "end")) {
		h.until(pagerState(1, "end"))
	}
}

// $PAGER is a plain path, which fish, splitting no variables, can run too.
func TestFishPager(t *testing.T) {
	fish := os.Getenv("FISH")
	if fish == "" {
		fish = "fish"
	}
	if _, err := exec.LookPath(fish); err != nil {
		t.Skip("no fish")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	h := startWith(t, Options{Shell: fish, Dir: home, Rows: 10, Pager: exe})
	h.run(1, `seq 5 | $PAGER`)
	if got := h.out[1]["pager"]; got != seq(1, 5) {
		t.Errorf("paged output %q, stderr %q", got, h.out[1]["stderr"])
	}
}

func TestNextCommandClosesPager(t *testing.T) {
	h := startPaged(t)
	// seq fits in the pipe and exits, leaving most of it unread.
	h.run(1, `seq 2000 | sh -c "$PAGER"`)
	h.run(2, "echo next")
	if !h.seen(pagerState(1, "closed")) {
		h.until(pagerState(1, "closed"))
	}
	if got := h.out[1]["pager"]; got != seq(1, 30) {
		t.Errorf("paged output %q", got)
	}
}

func TestPagerOutsideCommandPrints(t *testing.T) {
	h := startPaged(t)
	// A pager started in the background, once its command has finished,
	// isn't anyone's: it prints like cat.
	h.run(1, `(sleep 0.3; echo late | sh -c "$PAGER") &`)
	h.until(func(e Event) bool { return e.Kind == Output && strings.Contains(e.Data, "late") })
	if h.seen(func(e Event) bool { return e.Kind == Pager }) {
		t.Error("pager event for output outside a command")
	}
}

// seen reports whether an event already received matches.
func (h *harness) seen(match func(Event) bool) bool {
	for _, e := range h.log {
		if match(e) {
			return true
		}
	}
	return false
}

func TestPagerSearch(t *testing.T) {
	h := startPaged(t)
	if err := h.s.Run(1, `{ seq 1000; echo needle; seq 100000; } | sh -c "$PAGER"`); err != nil {
		t.Fatal(err)
	}
	h.until(pagerState(1, "paused"))
	h.s.PagerSearch(1, "needle")
	if e := h.until(pagerState(1, "found")); e.Lines != 1001 {
		t.Errorf("found at line %d, want 1001", e.Lines)
	}
	// Then a screen more (10 rows), and it waits again.
	if e := h.until(pagerState(1, "paused")); e.Lines != 1011 {
		t.Errorf("paused after %d lines, want 1011", e.Lines)
	}
	h.s.PagerSearch(1, "absent")
	h.until(pagerState(1, "notfound"))
	// Searching read to the end, so the command may have exited already.
	exited := func(e Event) bool { return e.Kind == Exit && e.ID == 1 }
	for _, e := range h.log {
		if exited(e) {
			return
		}
	}
	h.s.PagerClose(1)
	h.until(exited)
}

func TestInterruptWhilePaged(t *testing.T) {
	h := startPaged(t)
	if err := h.s.Run(1, `seq 1000000 | sh -c "$PAGER"`); err != nil {
		t.Fatal(err)
	}
	h.until(pagerState(1, "paused"))
	h.noExit(1)
	// ^C ends the command, and what it left unread goes.
	if err := h.s.Interrupt(1); err != nil {
		t.Fatal(err)
	}
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if !h.seen(pagerState(1, "closed")) {
		h.until(pagerState(1, "closed"))
	}
}

func TestProgramPagesItself(t *testing.T) {
	h := startPaged(t)
	// Any program can mark its output as paged, without a pid to signal.
	if err := h.s.Run(1, `printf '\e]6973;page\a'; seq 1000000; printf '\e]6973;page-end\a'; echo after`); err != nil {
		t.Fatal(err)
	}
	h.until(pagerState(1, "paused"))
	h.noExit(1)
	// Closed, the rest is discarded, and the command goes on.
	h.s.PagerClose(1)
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if got := h.out[1]["stdout"]; got != "after\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestPagerCloseSignalsOnlyTheForeground(t *testing.T) {
	h := startPaged(t)
	// A marker naming a process outside the running command, here a
	// background job: closing doesn't signal it.
	if err := h.s.Run(1, `sleep 30 & bg=$!; printf '\e]6973;page;%d\a' $bg; seq 1000000`); err != nil {
		t.Fatal(err)
	}
	h.until(pagerState(1, "paused"))
	h.s.PagerClose(1)
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	h.run(2, `kill -0 $bg && echo alive; kill $bg`)
	if got := h.out[2]["stdout"]; got != "alive\r\n" {
		t.Errorf("stdout %q", got)
	}
}

func TestPagerIntoFileCopies(t *testing.T) {
	h := startPaged(t)
	h.run(1, `seq 3 | sh -c "$PAGER" > f; od -c f | head -2`)
	if h.seen(func(e Event) bool { return e.Kind == Pager }) {
		t.Error("pager event for output into a file")
	}
	if got := h.out[1]["stdout"]; strings.Contains(got, "033") || !strings.Contains(got, `1  \n   2  \n   3  \n`) {
		t.Errorf("file %q", got)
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
	h := startPaged(t)
	h.s.Run(1, `su nobody -s /bin/sh -c 'id -un; echo paged | $PAGER'`)
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if out, err := h.out[1]["pager"], h.out[1]["stderr"]; !strings.Contains(out, "paged") || err != "" {
		t.Errorf("paged %q, stderr %q", out, err)
	}
}
