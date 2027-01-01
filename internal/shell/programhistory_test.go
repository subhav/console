//go:build unix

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
	h := start(t, "bash")
	replAs(t, h.home, "replprobe")
	// given asks for the history of a command's program.
	given := func(id int, want ...string) {
		t.Helper()
		if err := h.s.ProgramHistory(id); err != nil {
			t.Fatal(err)
		}
		if e := until(h, func(History) bool { return true }); e.ID != id || !slices.Equal(e.Entries, want) {
			t.Errorf("history %d %q, want %q", e.ID, e.Entries, want)
		}
	}

	// A line typed unseen (a password), then two seen.
	id := h.begin(`stty -echo; ./replprobe -n1 >/dev/null; stty echo; ./replprobe -n1 >/dev/null; ./replprobe -n1 >/dev/null`)
	h.job(id, "replprobe")
	h.input(id, "secret\n")
	h.job(id, "replprobe")
	h.input(id, "seen\n")
	h.job(id, "replprobe")
	given(id, "seen")
	h.input(id, "\x04")
	h.exit(id)

	// A program's history file, where its environment says, then what
	// it's been given here.
	replAs(t, h.home, "sqlite3")
	file := filepath.Join(h.home, "history")
	if err := os.WriteFile(file, []byte("_HiStOrY_V2_\nselect\\0401;\nagain\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	id = h.begin(`export SQLITE_HISTORY=` + file + `; ./sqlite3 -n1 >/dev/null; ./sqlite3 -n1 >/dev/null`)
	h.job(id, "sqlite3")
	h.input(id, "again\n")
	h.job(id, "sqlite3")
	given(id, "select 1;", "again")
	h.input(id, "\x04")
	h.exit(id)
}
