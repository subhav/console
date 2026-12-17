package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestReadHistoryFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if got, want := readHistoryFile(write("readline", "1+2\n\nprint('a b')\n")), []string{"1+2", "print('a b')"}; !slices.Equal(got, want) {
		t.Errorf("readline's: %q, want %q", got, want)
	}
	if got, want := readHistoryFile(write("libedit", "_HiStOrY_V2_\nselect\\0401;\n\\134n\n")), []string{"select 1;", `\n`}; !slices.Equal(got, want) {
		t.Errorf("libedit's: %q, want %q", got, want)
	}
	if got := readHistoryFile(filepath.Join(dir, "none")); got != nil {
		t.Errorf("a file that isn't there: %q", got)
	}
}

func TestLastOfEach(t *testing.T) {
	if got, want := lastOfEach([]string{"a", "b", "a", "c", "b"}), []string{"a", "c", "b"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestProgramKey(t *testing.T) {
	for name, want := range map[string]string{"python3.12": "python", "python3": "python", "sqlite3": "sqlite", "psql": "psql", "": ""} {
		if got := programKey(name); got != want {
			t.Errorf("programKey(%q) = %q, want %q", name, got, want)
		}
	}
}

// replAs copies head to dir, as name: a program that reads lines, by
// another name.
func replAs(t *testing.T, dir, name string) {
	t.Helper()
	head, err := exec.LookPath("head")
	if err != nil {
		t.Skip("no head")
	}
	b, err := os.ReadFile(head)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestProgramHistory(t *testing.T) {
	h := start(t)
	dir := t.TempDir()
	replAs(t, dir, "replprobe")
	isProbe := func(e Event) bool { return e.Kind == Job && e.ID == 1 && e.Name == "replprobe" }
	// A line typed unseen (a password), then two seen.
	if err := h.s.Run(1, `cd `+dir+`; stty -echo; ./replprobe -n1 >/dev/null; stty echo; ./replprobe -n1 >/dev/null; ./replprobe -n1 >/dev/null`); err != nil {
		t.Fatal(err)
	}
	h.until(isProbe)
	h.s.Input(1, "secret\n")
	h.until(isProbe)
	h.s.Input(1, "seen\n")
	h.until(isProbe)
	h.s.ProgramHistory(1)
	e := h.until(func(e Event) bool { return e.Kind == History })
	if want := []string{"seen"}; e.ID != 1 || !slices.Equal(e.Entries, want) {
		t.Errorf("history %d %q, want %q", e.ID, e.Entries, want)
	}
	h.s.Input(1, "\x04")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 1 })
	if err := h.s.ProgramHistory(1); err != ErrNotRunning {
		t.Errorf("history of a finished command: %v", err)
	}

	// A program's history file, where its environment says, then what
	// it's been given here.
	replAs(t, dir, "sqlite3")
	file := filepath.Join(dir, "history")
	if err := os.WriteFile(file, []byte("_HiStOrY_V2_\nselect\\0401;\nagain\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	isSqlite := func(e Event) bool { return e.Kind == Job && e.ID == 2 && e.Name == "sqlite3" }
	if err := h.s.Run(2, `cd `+dir+`; export SQLITE_HISTORY=`+file+`; ./sqlite3 -n1 >/dev/null; ./sqlite3 -n1 >/dev/null`); err != nil {
		t.Fatal(err)
	}
	h.until(isSqlite)
	h.s.Input(2, "again\n")
	h.until(isSqlite)
	h.s.ProgramHistory(2)
	e = h.until(func(e Event) bool { return e.Kind == History })
	if want := []string{"select 1;", "again"}; e.ID != 2 || !slices.Equal(e.Entries, want) {
		t.Errorf("history %d %q, want %q", e.ID, e.Entries, want)
	}
	h.s.Input(2, "\x04")
	h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 2 })
}
