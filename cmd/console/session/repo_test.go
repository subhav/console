package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tree makes a folder of files, by name: a folder's ends with a slash. One
// that starts with #! is a program.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	top := t.TempDir()
	for name, text := range files {
		path := filepath.Join(top, name)
		if strings.HasSuffix(name, "/") {
			os.MkdirAll(path, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(path), 0o755)
		mode := os.FileMode(0o644)
		if strings.HasPrefix(text, "#!") {
			mode = 0o755
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	return top
}

func TestFindRepo(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567\n"
	top := tree(t, map[string]string{
		"app/.git/HEAD":              "ref: refs/heads/main\n",
		"app/web/src/":               "",
		"detached/.git/HEAD":         commit,
		"app/.git/worktrees/wt/HEAD": "ref: refs/heads/feature/x\n",
		"wt/.git":                    "gitdir: ../app/.git/worktrees/wt\n",
		"colocated/.git/HEAD":        commit,
		"colocated/.jj/":             "",
		"plain/":                     "",
	})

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
