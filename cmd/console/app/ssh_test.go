package app

import (
	"os"
	"os/exec"
	"path/filepath"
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

func TestProbe(t *testing.T) {
	for _, shell := range []string{"bash", "fish"} {
		t.Run(shell, func(t *testing.T) {
			home := t.TempDir()
			copy := filepath.Join(home, ".cache/raggedy-console/abc/console")
			os.MkdirAll(filepath.Dir(copy), 0o755)
			os.WriteFile(copy, nil, 0o755)
			for xdg, want := range map[string]string{
				"":                       home + "/.cache/raggedy-console\n" + copy,
				"relative":               home + "/.cache/raggedy-console\n" + copy, // not a path, so ignored
				filepath.Join(home, "c"): filepath.Join(home, "c") + "/raggedy-console",
			} {
				env := []string{"HOME=" + home}
				if xdg != "" {
					env = append(env, "XDG_CACHE_HOME="+xdg)
				}
				lines := strings.SplitN(strings.TrimSpace(asLoginShell(t, shell, probe, env, "")), "\n", 2)
				if len(strings.Fields(lines[0])) != 2 || lines[1] != want {
					t.Errorf("XDG_CACHE_HOME=%q: %q, want uname and %q", xdg, lines, want)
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
