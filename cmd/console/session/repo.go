package session

import (
	"os"
	"path/filepath"
	"strings"
)

// A repo is the version-controlled tree a directory is in.
type repo struct {
	root   string // its top folder, or "" outside any
	vcs    string // "jj" or "git"
	branch string // git's: the branch checked out, or the commit, short
}

// findRepo finds the repo dir is in: the nearest folder with a .jj or a
// .git, .jj first, as jj may share a .git with git, whose HEAD is then
// detached, so misleads. It reads git's HEAD itself: a few file reads and
// no process, each time the shell's folder is reported.
func findRepo(dir string) repo {
	if dir == "" {
		return repo{}
	}
	for d := dir; ; {
		if fi, err := os.Stat(filepath.Join(d, ".jj")); err == nil && fi.IsDir() {
			return repo{root: d, vcs: "jj"}
		}
		if branch, ok := gitHead(d); ok {
			return repo{root: d, vcs: "git", branch: branch}
		}
		parent := filepath.Dir(d)
		if parent == d {
			return repo{}
		}
		d = parent
	}
}

// gitHead reads the HEAD of the git repo whose top folder is d: ok if d is
// one, and the branch, or the commit, short, or "" if it can't be read.
func gitHead(d string) (branch string, ok bool) {
	git := filepath.Join(d, ".git")
	fi, err := os.Stat(git)
	if err != nil {
		return "", false
	}
	// A worktree's or a submodule's .git is a file naming the real one.
	if !fi.IsDir() {
		b, err := os.ReadFile(git)
		path, found := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
		if err != nil || !found {
			return "", true
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(d, path)
		}
		git = path
	}
	b, err := os.ReadFile(filepath.Join(git, "HEAD"))
	if err != nil {
		return "", true
	}
	head := strings.TrimSpace(string(b))
	if ref, found := strings.CutPrefix(head, "ref: "); found {
		return strings.TrimPrefix(ref, "refs/heads/"), true
	}
	if len(head) > 7 {
		head = head[:7]
	}
	return head, true
}
