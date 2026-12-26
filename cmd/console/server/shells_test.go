package server

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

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
