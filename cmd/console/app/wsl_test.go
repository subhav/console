package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Sessions in WSL run a copy of the console, as it is on Windows' disk now.
func TestRunInWSL(t *testing.T) {
	for _, sh := range [][]string{{"dash"}, {"bash"}, {"busybox", "sh"}} {
		t.Run(sh[0], func(t *testing.T) {
			if _, err := exec.LookPath(sh[0]); err != nil {
				t.Skip("no " + sh[0])
			}
			home, windows := t.TempDir(), filepath.Join(t.TempDir(), "a user", "console")
			os.Mkdir(filepath.Dir(windows), 0o700)
			bin := t.TempDir()
			os.WriteFile(filepath.Join(bin, "wslpath"), []byte("#!/bin/sh\necho \"$2\"\n"), 0o755)
			install := func(version string, at time.Time) {
				os.WriteFile(windows, []byte("#!/bin/sh\necho "+version+` "$0" "$PWD" "$@"`+"\n"), 0o755)
				os.Chtimes(windows, at, at)
			}
			run := func() string {
				cmd := exec.Command(sh[0], append(sh[1:], "-c", runInWSL, "sh", windows, "server", "a b")...)
				cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":" + os.Getenv("PATH")}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				return strings.TrimSpace(string(out))
			}
			cache := filepath.Join(home, ".cache/raggedy-console")
			is := func(version, at string) {
				t.Helper()
				if got, want := run(), version+" "+at+" "+home+" server a b"; got != want {
					t.Errorf("ran %q, want %q", got, want)
				}
			}
			copied := filepath.Join(cache, "console-wsl")
			now := time.Now()
			install("v2", now)
			is("v2", copied)
			before, _ := os.Stat(copied)
			is("v2", copied)
			if after, _ := os.Stat(copied); !os.SameFile(before, after) {
				t.Error("copied again")
			}
			install("v3", now.Add(time.Second))
			is("v3", copied)
			install("v1", now.Add(-time.Hour)) // an older build
			is("v1", copied)
			if files, _ := os.ReadDir(cache); len(files) != 1 {
				t.Errorf("left %v", files)
			}
			// With nowhere to copy it to, it runs where it is.
			os.RemoveAll(cache)
			os.WriteFile(cache, nil, 0o600)
			is("v1", windows)
		})
	}
}
