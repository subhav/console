package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestOpenFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	text := write("a b.txt", 0o644)
	script := write("run.sh", 0o755)
	launcher := write("x.desktop", 0o644)
	host, _ := os.Hostname()

	var opened []string
	opener = func(path string) *exec.Cmd {
		opened = append(opened, path)
		return exec.Command("true")
	}

	for _, uri := range []string{
		"file://" + strings.ReplaceAll(text, " ", "%20"),
		"file://localhost" + dir,
		"file://" + host + text,
	} {
		if err := openFile(uri); err != nil {
			t.Errorf("%s: %v", uri, err)
		}
	}
	if want := []string{text, dir, text}; !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}

	opened = nil
	for _, uri := range []string{
		"file://" + script,
		"file://" + launcher,
		"file://elsewhere.example" + text,
		"file://" + dir + "/missing",
		"https://example.com/",
		"file:relative",
	} {
		if err := openFile(uri); err == nil {
			t.Errorf("%s: opened", uri)
		}
	}
	if len(opened) > 0 {
		t.Errorf("opened %q", opened)
	}

	opener = func(string) *exec.Cmd { return exec.Command("sh", "-c", "echo no handler >&2; exit 3") }
	if err := openFile("file://" + text); err == nil || !strings.Contains(err.Error(), "no handler") {
		t.Errorf("a failing opener: %v", err)
	}
}

// On WSL, Windows opens the file, by its Windows path.
func TestWindowsOpener(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	fake := func(name, script string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fake("wslpath", `printf '\\\\wsl.localhost\\Ubuntu%s' "$(printf %s "$2" | tr / '\\\\')"`)
	fake("explorer.exe", `printf '%s\n' "$@" >> `+log+`; exit 1`)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	path := "/home/me/a b; $(rm -rf x).txt"
	if err := windowsOpener(path).Run(); err != nil {
		t.Fatalf("explorer.exe exits 1 even when it worked: %v", err)
	}
	got, _ := os.ReadFile(log)
	if want := `\\wsl.localhost\Ubuntu\home\me\a b; $(rm -rf x).txt` + "\n"; string(got) != want {
		t.Errorf("explorer.exe got %q, want %q", got, want)
	}
}

// A location opens in an editor at its line, if there's one that can go to
// a line; else as any file does.
func TestOpenAtLine(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	script := filepath.Join(dir, "run.sh")
	for _, p := range []string{src, script} {
		if err := os.WriteFile(p, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(dir, "log")
	fake := filepath.Join(dir, "editor")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> "+log+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var found []string // what's installed
	lookPath = func(name string) (string, error) {
		if slices.Contains(found, name) {
			return fake, nil
		}
		return "", exec.ErrNotFound
	}
	defer func() { lookPath = exec.LookPath }()
	var opened []string
	opener = func(path string) *exec.Cmd {
		opened = append(opened, path)
		return exec.Command("true")
	}
	edited := func() string {
		b, _ := os.ReadFile(log)
		os.Remove(log)
		return strings.TrimSpace(string(b))
	}

	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "vim")
	found = []string{"vim", "code"}
	if err := openFile("file://" + src + "#12:5"); err != nil {
		t.Fatal(err)
	}
	if got, want := edited(), "--goto "+src+":12:5"; got != want {
		t.Errorf("code got %q, want %q", got, want)
	}

	// A script is a file to an editor, not a program.
	t.Setenv("VISUAL", "subl -n")
	found = []string{"subl"}
	if err := openFile("file://" + script + "#3"); err != nil {
		t.Fatal(err)
	}
	if got, want := edited(), "-n "+script+":3"; got != want {
		t.Errorf("subl got %q, want %q", got, want)
	}

	// No editor that goes to a line: opened as a file, but not a program.
	found = nil
	if err := openFile("file://" + src + "#bad"); err == nil {
		t.Error("an executable opened without an editor")
	}
	if err := os.Chmod(src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := openFile("file://" + src + "#12"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(opened, []string{src}) || edited() != "" {
		t.Errorf("opened %q", opened)
	}
	if err := openFile("file://" + dir + "/gone.go#1"); err == nil || !strings.Contains(err.Error(), "there's no") {
		t.Errorf("a missing file: %v", err)
	}
}

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return "file://" + p
	}
	text := write("a.go", []byte("package a\n"))
	if got, err := readFile(text + "#1:3"); got != "package a\n" || err != nil {
		t.Errorf("a.go: %q, %v", got, err)
	}
	for _, uri := range []string{
		write("bin", []byte("\x7fELF\x00")),
		write("latin1.txt", []byte("caf\xe9")),
		write("big.txt", make([]byte, maxShown+1)),
		"file://" + dir,
		"file://" + dir + "/missing",
		"file://elsewhere.example" + strings.TrimPrefix(text, "file://"),
	} {
		if _, err := readFile(uri); err == nil {
			t.Errorf("%s: read", uri)
		}
	}
}

func TestHasDesktop(t *testing.T) {
	if isWSL() || runtime.GOOS != "linux" {
		t.Skip("Linux, outside WSL, says by its display")
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	if hasDesktop() {
		t.Error("a desktop without a display")
	}
	t.Setenv("DISPLAY", "localhost:10.0") // as ssh -X forwards it
	if !hasDesktop() {
		t.Error("no desktop with a display")
	}
}
