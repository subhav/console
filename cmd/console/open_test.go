package main

import (
	"os"
	"os/exec"
	"path/filepath"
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
