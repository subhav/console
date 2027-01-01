package server

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestInstalledShells(t *testing.T) {
	dir := t.TempDir()
	bin, opt := filepath.Join(dir, "bin"), filepath.Join(dir, "opt")
	for _, path := range []string{bin + "/bash", bin + "/zsh", opt + "/zsh", opt + "/fish", opt + "/tcsh"} {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755)
	}
	t.Setenv("PATH", bin)
	etc := filepath.Join(dir, "shells")
	os.WriteFile(etc, []byte("# shells\n"+opt+"/tcsh\n"+opt+"/zsh\n"+opt+"/fish\n"+opt+"/osh\n"), 0o644)
	for one, same := range map[string]string{"/usr/bin/bash": "bash", "fish": opt + "/fish", "/home/me/osh": "/home/me/osh"} {
		if got, is := installedShells(one, etc); !slices.Equal(got, []string{"bash", "zsh", opt + "/fish"}) || is != same {
			t.Errorf("with %s: %q, %q, want %q", one, got, is, same)
		}
	}
	if got, _ := installedShells("bash", dir+"/none"); !slices.Equal(got, []string{"bash", "zsh"}) {
		t.Errorf("with no list: %q", got)
	}

	// What the app asks for is over what this was started with; but not a shell it only prefers, if it isn't here.
	c := Config{Dir: "/home/me", Shell: "bash"}
	if got, want := (sessionOptions{PreferredShells: []string{"fish", "zsh", "bash"}, Dir: "~/src", KeepOutput: 8}).applyTo(c), (Config{Dir: "~/src", Shell: "zsh", KeepOutput: 8}); got != want {
		t.Errorf("over: %+v, want %+v", got, want)
	}
	if got := (sessionOptions{Shell: "fish", PreferredShells: []string{"zsh"}}).applyTo(c).Shell; got != "fish" {
		t.Errorf("with fish asked for, it's %s", got)
	}
	for _, sh := range []string{"", "fish", opt + "/tcsh"} {
		if got := (sessionOptions{PreferredShells: []string{sh}}).applyTo(c); got != c {
			t.Errorf("over, with the shell %q: %+v, want %+v", sh, got, c)
		}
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
