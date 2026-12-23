package app

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The commands run on a host, as ssh has the user's shell run them: bash's
// or fish's, which reads sh's quoting differently.
func asLoginShell(t *testing.T, shell, command string, env []string, stdin string) string {
	t.Helper()
	if _, err := exec.LookPath(shell); err != nil {
		t.Skip("no " + shell)
	}
	cmd := exec.Command(shell, "-c", command)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, env...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil && !isAbsent(out) { // which has no answer
		t.Fatalf("%s: %v: %s", shell, err, out)
	}
	return string(out)
}

// It runs the copy, or says what the host is and where copies go.
func TestRunCopy(t *testing.T) {
	for _, shell := range []string{"bash", "fish"} {
		t.Run(shell, func(t *testing.T) {
			home := t.TempDir()
			there := filepath.Join(home, ".cache/raggedy-console/abc/console")
			os.MkdirAll(filepath.Dir(there), 0o755)
			os.WriteFile(there, []byte("#!/bin/sh\necho ran \"$@\"\n"), 0o755)
			command := runCopy(map[string]string{"linux/amd64": "abc", "linux/arm64": "abc", "darwin/arm64": "abc", "darwin/amd64": "abc"})
			const ran = "ran host -dir=it's here"
			for xdg, want := range map[string]string{
				"":                       ran,
				"relative":               ran, // not a path, so ignored
				filepath.Join(home, "c"): filepath.Join(home, "c") + "/raggedy-console",
				// Set in ~/.profile, which says something, and reads stdin.
				"profile": filepath.Join(home, "p") + "/raggedy-console",
				// A ~/.profile that fails, which only leaves it unread.
				"broken": ran,
			} {
				env := []string{"HOME=" + home}
				os.Remove(filepath.Join(home, ".profile"))
				switch xdg {
				case "":
				case "profile":
					os.WriteFile(filepath.Join(home, ".profile"), []byte("echo Welcome\nread line\nexport XDG_CACHE_HOME="+filepath.Join(home, "p")+"\n"), 0o644)
				case "broken":
					os.WriteFile(filepath.Join(home, ".profile"), []byte("echo Welcome\nif then\nexit 3\n"), 0o644)
				default:
					env = append(env, "XDG_CACHE_HOME="+xdg)
				}
				got := strings.TrimSpace(asLoginShell(t, shell, command+" host "+shellQuote("-dir=it's here"), env, ""))
				if want != ran {
					var a absent
					if err := json.Unmarshal([]byte(got), &a); err != nil || !isAbsent([]byte(got)) || a.os() != runtime.GOOS || a.arch() != runtime.GOARCH {
						t.Errorf("XDG_CACHE_HOME=%q: %q", xdg, got)
					}
					got = a.Cache
				}
				if got != want {
					t.Errorf("XDG_CACHE_HOME=%q: %q, want %q", xdg, got, want)
				}
			}
		})
	}
}

// One that's absent is copied, whole or not at all, and run, with what follows
// it as its input.
func TestSendConsole(t *testing.T) {
	for _, shell := range []string{"bash", "fish"} {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "built")
			os.WriteFile(bin, []byte("#!/bin/sh\necho ran \"$@\" $s$k$d$n$c; cat\n"), 0o755)
			var sent bytes.Buffer
			if err := sendConsole(bin, "", &sent); err != nil {
				t.Fatal(err)
			}
			key, _ := fileKey(bin)
			cache := filepath.Join(dir, "it is here")
			there := filepath.Join(cache, "raggedy-console", key, "console")
			run := func(stdin string) (string, error) {
				cmd := exec.Command(shell, "-c", runCopy(nil)+" host")
				cmd.Env = []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "HOME=" + dir, "XDG_CACHE_HOME=" + cache, "s=1", "k=2", "d=3", "n=4", "c=5"}
				cmd.Stdin = strings.NewReader(stdin)
				out, err := cmd.Output()
				_, after, _ := strings.Cut(string(out), "}\n")
				return after, err
			}
			if _, err := exec.LookPath(shell); err != nil {
				t.Skip("no " + shell)
			}
			if _, err := run(sent.String()[:sent.Len()-20]); err == nil {
				t.Error("ran with half of it")
			}
			if left, _ := filepath.Glob(filepath.Dir(there) + "/*"); len(left) != 0 {
				t.Errorf("half of it left %q", left)
			}
			if out, err := run(sent.String() + "and more"); err != nil || out != "ran host 12345\nand more" {
				t.Errorf("%q %v", out, err)
			}
			if fi, err := os.Stat(there); err != nil || fi.Mode()&0o100 == 0 {
				t.Errorf("%v %v", fi, err)
			}
			// Or the one on its PATH.
			os.WriteFile(filepath.Join(dir, "console"), []byte("#!/bin/sh\necho installed \"$@\"\n"), 0o755)
			if out, err := run("0 -\n"); err != nil || out != "installed host\n" {
				t.Errorf("%q %v", out, err)
			}
		})
	}
}
