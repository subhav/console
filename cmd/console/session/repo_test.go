package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindRepo(t *testing.T) {
	top := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		path = filepath.Join(top, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkdir := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(top, path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("app/.git/HEAD", "ref: refs/heads/main\n")
	mkdir("app/web/src")
	write("detached/.git/HEAD", "0123456789abcdef0123456789abcdef01234567\n")
	write("app/.git/worktrees/wt/HEAD", "ref: refs/heads/feature/x\n")
	write("wt/.git", "gitdir: ../app/.git/worktrees/wt\n")
	write("colocated/.git/HEAD", "0123456789abcdef0123456789abcdef01234567\n")
	mkdir("colocated/.jj")
	mkdir("plain")

	for dir, want := range map[string]repo{
		"app/web/src": {root: "app", vcs: "git", branch: "main"},
		"app":         {root: "app", vcs: "git", branch: "main"},
		"detached":    {root: "detached", vcs: "git", branch: "0123456"},
		"wt":          {root: "wt", vcs: "git", branch: "feature/x"},
		"colocated":   {root: "colocated", vcs: "jj"},
	} {
		got := findRepo(filepath.Join(top, dir))
		want.root = filepath.Join(top, want.root)
		if got != want {
			t.Errorf("%s: %+v, want %+v", dir, got, want)
		}
	}
	// Outside any here (the temporary folder may be in one, further up).
	if r := findRepo(filepath.Join(top, "plain")); strings.HasPrefix(r.root, top) {
		t.Errorf("plain: %+v", r)
	}
	if r := findRepo(""); r != (repo{}) {
		t.Errorf("no folder: %+v", r)
	}
}
