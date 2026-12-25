package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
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
			const ran = "ran server -dir=it's here"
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
				got := strings.TrimSpace(asLoginShell(t, shell, command+" server "+shellQuote("-dir=it's here"), env, ""))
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
			// more is sent once it runs, as the app does: a Mac's head reads past its end.
			run := func(stdin, more string) (string, error) {
				cmd := exec.Command(shell, "-c", runCopy(nil)+" server")
				cmd.Env = []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "HOME=" + dir, "XDG_CACHE_HOME=" + cache, "s=1", "k=2", "d=3", "n=4", "c=5"}
				in, _ := cmd.StdinPipe()
				pipe, _ := cmd.StdoutPipe()
				if err := cmd.Start(); err != nil {
					return "", err
				}
				io.WriteString(in, stdin)
				out := bufio.NewReader(pipe)
				var said string
				if more != "" {
					out.ReadString('\n') // absent
					said, _ = out.ReadString('\n')
					io.WriteString(in, more)
				}
				in.Close()
				rest, _ := io.ReadAll(out)
				if more == "" {
					_, after, _ := strings.Cut(string(rest), "}\n")
					rest = []byte(after)
				}
				return said + string(rest), cmd.Wait()
			}
			if _, err := exec.LookPath(shell); err != nil {
				t.Skip("no " + shell)
			}
			if _, err := run(sent.String()[:sent.Len()-20], ""); err == nil {
				t.Error("ran with half of it")
			}
			if left, _ := filepath.Glob(filepath.Dir(there) + "/*"); len(left) != 0 {
				t.Errorf("half of it left %q", left)
			}
			if out, err := run(sent.String(), "and more"); err != nil || out != "ran server 12345\nand more" {
				t.Errorf("%q %v", out, err)
			}
			if fi, err := os.Stat(there); err != nil || fi.Mode()&0o100 == 0 {
				t.Errorf("%v %v", fi, err)
			}
			// Or the one on its PATH.
			os.WriteFile(filepath.Join(dir, "console"), []byte("#!/bin/sh\necho installed \"$@\"\n"), 0o755)
			if out, err := run("0 -\n", ""); err != nil || out != "installed server\n" {
				t.Errorf("%q %v", out, err)
			}
		})
	}
}

// Where copies can't be in the cache folder, they're in the temporary one, in
// a folder that's the user's. With BusyBox's tools too.
func TestSendConsoleElsewhere(t *testing.T) {
	for _, tools := range []string{"system", "busybox"} {
		t.Run(tools, func(t *testing.T) {
			dir := t.TempDir()
			path := os.Getenv("PATH")
			if tools == "busybox" {
				busybox, err := exec.LookPath("busybox")
				if err != nil {
					t.Skip("no busybox")
				}
				path = filepath.Join(dir, "bin")
				os.Mkdir(path, 0o755)
				if err := exec.Command(busybox, "--install", "-s", path).Run(); err != nil {
					t.Skip(err)
				}
			}
			bin := filepath.Join(dir, "built")
			os.WriteFile(bin, []byte("#!/bin/sh\n[ \"$1\" = -h ] || { echo ran \"$@\"; cat; }\n"), 0o755)
			var sent bytes.Buffer
			if err := sendConsole(bin, "", &sent); err != nil {
				t.Fatal(err)
			}
			key, _ := fileKey(bin)
			tmp := filepath.Join(dir, "tmp")
			os.Mkdir(tmp, 0o755)
			ours := filepath.Join(tmp, "raggedy-console-"+strconv.Itoa(os.Getuid()))
			// As the app does, it's sent when it's asked for: BusyBox's head
			// reads ahead.
			run := func() (asked int, out string, err error) {
				sh := "/bin/sh"
				if tools == "busybox" {
					sh = filepath.Join(path, "sh")
				}
				cmd := exec.Command(sh, "-c", runCopy(map[string]string{"linux/amd64": key, "linux/arm64": key, "darwin/arm64": key})+" server")
				// A file, where the cache folder would be, can't be one.
				cmd.Env = []string{"PATH=" + path, "HOME=" + dir, "XDG_CACHE_HOME=" + bin, "TMPDIR=" + tmp}
				in, _ := cmd.StdinPipe()
				from, _ := cmd.StdoutPipe()
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				for r := bufio.NewReader(from); ; {
					line, err := r.ReadString('\n')
					if isAbsent([]byte(line)) {
						asked++
						in.Write(sent.Bytes())
						continue
					}
					out += line
					if err != nil {
						break
					}
					in.Write([]byte("more"))
					in.Close()
				}
				return asked, out, cmd.Wait()
			}
			// Not in someone else's: a link is as good as that.
			os.Symlink(dir, ours)
			if _, out, err := run(); err == nil {
				t.Errorf("through a link: %q", out)
			}
			os.Remove(ours)
			if asked, out, err := run(); err != nil || asked != 2 || out != "ran server\nmore" {
				t.Errorf("asked %d, %q %v", asked, out, err)
			}
			if fi, err := os.Stat(ours); err != nil || fi.Mode().Perm() != 0o700 {
				t.Errorf("%v %v", fi, err)
			}
			if asked, out, err := run(); err != nil || asked != 0 || out != "ran server\nmore" {
				t.Errorf("again: asked %d, %q %v", asked, out, err)
			}
		})
	}
}
