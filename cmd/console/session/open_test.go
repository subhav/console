package session

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

func TestOpenFile(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir()) // a Mac's has one in it
	if err != nil {
		t.Fatal(err)
	}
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
		if err := openFile(protocol.Open{URI: uri}); err != nil {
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
		if err := openFile(protocol.Open{URI: uri}); err == nil {
			t.Errorf("%s: opened", uri)
		}
	}
	if len(opened) > 0 {
		t.Errorf("opened %q", opened)
	}

	opener = func(string) *exec.Cmd { return exec.Command("sh", "-c", "echo no handler >&2; exit 3") }
	if err := openFile(protocol.Open{URI: "file://" + text}); err == nil || !strings.Contains(err.Error(), "no handler") {
		t.Errorf("a failing opener: %v", err)
	}
}

// On WSL, Windows opens the file, by its Windows path.
func TestWindowsOpener(t *testing.T) {
	bin := tree(t, map[string]string{
		"wslpath":      "#!/bin/sh\n" + `printf '\\\\wsl.localhost\\Ubuntu%s' "$(printf %s "$2" | tr / '\\\\')"`,
		"explorer.exe": "#!/bin/sh\n" + `printf '%s\n' "$@" >> "${0%/*}/log"; exit 1`,
	})
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	path := "/home/me/a b; $(rm -rf x).txt"
	if err := windowsOpener(path).Run(); err != nil {
		t.Fatalf("explorer.exe exits 1 even when it worked: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(bin, "log"))
	if want := `\\wsl.localhost\Ubuntu\home\me\a b; $(rm -rf x).txt` + "\n"; string(got) != want {
		t.Errorf("explorer.exe got %q, want %q", got, want)
	}
}

// On WSL, what Windows would run is a program too, by its name: till the
// user says to open it.
func TestOpenFileWSL(t *testing.T) {
	t.Setenv("WSL_DISTRO_NAME", "Debian")
	defer func(o func(string) *exec.Cmd) { opener = o }(opener)
	var opened string
	opener = func(path string) *exec.Cmd {
		opened = filepath.Base(path)
		return exec.Command("true")
	}
	dir := tree(t, map[string]string{"next.js/": "", "a.txt": "", "a.js": "", "A.HTA": "", "a.vbs.": "", "a.exe": "", "a.lnk": "", "a.desktop": ""})
	os.Symlink("a.exe", filepath.Join(dir, "notes.txt"))
	for name, program := range map[string]string{
		"a.txt": "", "next.js": "",
		"a.js": "a.js", "A.HTA": "A.HTA", "a.vbs.": "a.vbs.",
		"a.exe": "a.exe", "a.lnk": "a.lnk", "a.desktop": "a.desktop", "notes.txt": "a.exe",
	} {
		opened = ""
		o := protocol.Open{URI: "file://" + dir + "/" + name}
		err := openFile(o)
		p, ok := errors.AsType[*programError](err)
		if ok != (program != "") || ok && (filepath.Base(p.path) != program || opened != "") {
			t.Errorf("%s: %v, opened %q", name, err, opened)
		}
		o.Program = true
		if err := openFile(o); err != nil || opened != cmp.Or(program, name) {
			t.Errorf("%s, once asked: %v, opened %q", name, err, opened)
		}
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
