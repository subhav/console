package server

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestDefaultShell(t *testing.T) {
	if runtime.GOOS == "darwin" {
		for user, want := range map[string]string{"/bin/bash": "zsh", "/bin/sh": "zsh", "": "zsh", "/opt/homebrew/bin/bash": "/opt/homebrew/bin/bash", "/bin/zsh": "/bin/zsh"} {
			t.Setenv("SHELL", user)
			if got := defaultShell(); got != want {
				t.Errorf("SHELL=%s: %q, want %q", user, got, want)
			}
		}
		return
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for _, c := range []struct{ user, want string }{{"/bin/zsh", "/bin/zsh"}, {"/bin/sh", "sh"}, {"/bin/tcsh", "sh"}, {"", "sh"}} {
		t.Setenv("SHELL", c.user)
		if got := defaultShell(); got != c.want {
			t.Errorf("SHELL=%s: %q, want %q", c.user, got, c.want)
		}
	}
	os.WriteFile(filepath.Join(bin, "bash"), nil, 0o755)
	t.Setenv("SHELL", "/bin/sh")
	if got := defaultShell(); got != "bash" {
		t.Errorf("with bash: %q", got)
	}
}
