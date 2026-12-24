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
		if err := openFile(uri, false); err != nil {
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
		if err := openFile(uri, false); err == nil {
			t.Errorf("%s: opened", uri)
		}
	}
	if len(opened) > 0 {
		t.Errorf("opened %q", opened)
	}

	opener = func(string) *exec.Cmd { return exec.Command("sh", "-c", "echo no handler >&2; exit 3") }
	if err := openFile("file://"+text, false); err == nil || !strings.Contains(err.Error(), "no handler") {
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

// On WSL, a script that Windows would run opens as text, and other programs
// don't open.
func TestOpenFileWSL(t *testing.T) {
	t.Setenv("WSL_DISTRO_NAME", "Debian")
	defer func(o func(string) *exec.Cmd, l func(string) (string, error)) { opener, lookPath = o, l }(opener, lookPath)
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	for name, script := range map[string]string{
		"wslpath": `echo "$2"`, "explorer.exe": `echo explorer >` + log, "notepad.exe": `echo notepad >` + log, "code": `echo code "$@" >` + log,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	opener = windowsOpener

	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "next.js"), 0o755)
	for _, name := range []string{"a.txt", "a.js", "A.HTA", "a.vbs.", "a.exe", "a.lnk", "a.desktop"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "run.py"), nil, 0o755)
	os.Symlink("a.exe", filepath.Join(dir, "notes.txt"))
	open := func(name string) string {
		os.Remove(log)
		if err := openFile("file://"+dir+"/"+name, false); err != nil {
			return "refused"
		}
		said, _ := os.ReadFile(log)
		return strings.TrimSpace(string(said))
	}
	for name, want := range map[string]string{
		"a.txt": "explorer", "next.js": "explorer",
		"a.js": "notepad", "A.HTA": "notepad", "a.vbs.": "notepad", "run.py": "notepad",
		"a.exe": "refused", "a.lnk": "refused", "a.desktop": "refused", "notes.txt": "refused",
	} {
		if got := open(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	lookPath = exec.LookPath
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	if got, want := open("a.js"), "code --goto "+dir+"/a.js"; got != want {
		t.Errorf("with VS Code: %q, want %q", got, want)
	}
}

// The user's editor opens a file at its line: $VISUAL's or $EDITOR's, if it's
// one that can, or else VS Code.
func TestOpenInEditor(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh") // a program, but to an editor, a file
	log := filepath.Join(dir, "log")
	fake := []byte("#!/bin/sh\necho \"${0##*/} $*\" > " + log + "\n")
	if err := os.WriteFile(script, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	defer func() { lookPath = exec.LookPath }()
	lookPath = func(name string) (string, error) { // only what's here
		path := filepath.Join(dir, name)
		_, err := os.Stat(path)
		return path, err
	}
	for _, c := range []struct{ visual, editor, installed, name, position, got string }{
		{"", "vim", "vim code", "VS Code", "#12:5", "code --goto " + script + ":12:5"},
		{"", "", "code", "VS Code", "", "code --goto " + script},
		{"subl -n", "kate", "subl kate", "Sublime Text", "#3", "subl -n " + script + ":3"},
		{"subl", "kate", "kate", "Kate", "#3", "kate --line 3 " + script},
		{"gedit", "", "gedit", "gedit", "#3:4", "gedit +3 " + script},
		{"gedit", "", "gedit", "gedit", "#bad", "gedit " + script},
	} {
		t.Setenv("VISUAL", c.visual)
		t.Setenv("EDITOR", c.editor)
		for name := range strings.FieldsSeq(c.installed) {
			if err := os.WriteFile(filepath.Join(dir, name), fake, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if e := findEditor(); e == nil || e.name != c.name {
			t.Errorf("%+v: found %+v", c, e)
		}
		if err := openFile("file://"+script+c.position, true); err != nil {
			t.Error(err)
		}
		if got, _ := os.ReadFile(log); strings.TrimSpace(string(got)) != c.got {
			t.Errorf("ran %q, want %q", got, c.got)
		}
		for name := range strings.FieldsSeq(c.installed) {
			os.Remove(filepath.Join(dir, name))
		}
	}
	t.Setenv("EDITOR", "vim")
	if err := openFile("file://"+script+"#1", true); err == nil {
		t.Error("opened with no editor")
	}
	// A line is only for an editor.
	if err := openFile("file://"+script+"#1", false); err == nil {
		t.Error("ran a program")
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
