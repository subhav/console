package session

import (
	"os"
	"path/filepath"
	"strings"
)

// A repo is the version-controlled tree a directory is in.
type repo struct {
	root   string // its top folder, or "" outside any
	branch string // git's: the branch checked out, or the commit, short
}

// findRepo finds the repo dir is in, by its .jj or .git, reading git's
// HEAD itself: a few file reads, and no process, each time the shell's
// directory is reported.
func findRepo(dir string) repo {
	if dir == "" {
		return repo{}
	}
	for d := dir; ; {
		// jj first: sharing .git with it, git's HEAD is detached at the
		// parent of jj's working copy, which would mislead.
		if fi, err := os.Stat(filepath.Join(d, ".jj")); err == nil && fi.IsDir() {
			return repo{root: d}
		}
		if branch, ok := gitHead(d); ok {
			return repo{root: d, branch: branch}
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
