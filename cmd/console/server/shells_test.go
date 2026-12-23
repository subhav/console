package server

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOtherShells(t *testing.T) {
	dir := t.TempDir()
	bin, opt := filepath.Join(dir, "bin"), filepath.Join(dir, "opt")
	for _, path := range []string{bin + "/bash", bin + "/zsh", opt + "/zsh", opt + "/fish", opt + "/tcsh"} {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755)
	}
	t.Setenv("PATH", bin)
	etc := filepath.Join(dir, "shells")
	os.WriteFile(etc, []byte("# shells\n"+opt+"/tcsh\n"+opt+"/zsh\n"+opt+"/fish\n"+opt+"/osh\n"), 0o644)
	for usual, want := range map[string][]string{
		"/usr/bin/bash": {"zsh", opt + "/fish"},
		"fish":          {"bash", "zsh"},
	} {
		if got := otherShells(usual, etc); !slices.Equal(got, want) {
			t.Errorf("besides %s: %q, want %q", usual, got, want)
		}
	}
	if got := otherShells("bash", dir+"/none"); !slices.Equal(got, []string{"zsh"}) {
		t.Errorf("with no list: %q", got)
	}
}
