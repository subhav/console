package app

import (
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
	if err != nil {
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

func TestCopyTo(t *testing.T) {
	for _, shell := range []string{"bash", "fish"} {
		t.Run(shell, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "it's here", "abc", "console")
			asLoginShell(t, shell, copyTo(path), nil, "#!/bin/sh\n")
			fi, err := os.Stat(path)
			if err != nil || fi.Mode()&0o100 == 0 {
				t.Fatalf("%v %v", fi, err)
			}
			if b, _ := os.ReadFile(path); string(b) != "#!/bin/sh\n" {
				t.Errorf("copied %q", b)
			}
		})
	}
}
