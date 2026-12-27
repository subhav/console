package host

import (
	"cmp"
	"encoding/base64"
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
		if err := openFile(protocol.Open{URI: "file://" + script + c.position, Editor: true}); err != nil {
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
	if err := openFile(protocol.Open{URI: "file://" + script + "#1", Editor: true}); err == nil {
		t.Error("opened with no editor")
	}
	// A line is only for an editor.
	if err := openFile(protocol.Open{URI: "file://" + script + "#1"}); err == nil {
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
	if got, err := readFile(text + "#1:3"); got.Data != "package a\n" || got.Picture != "" || err != nil {
		t.Errorf("a.go: %+v, %v", got, err)
	}
	for start, want := range map[string]string{
		"\x89PNG\r\n\x1a\n\x00": "image/png", "\xff\xd8\xff\xe0": "image/jpeg", "GIF89a\x00": "image/gif", "RIFF\x00\x01\x00\x00WEBPVP8 ": "image/webp",
	} {
		got, err := readFile(write("picture", []byte(start))) // whatever it's called
		if data, _ := base64.StdEncoding.DecodeString(got.Data); got.Picture != want || string(data) != start || err != nil {
			t.Errorf("%s: %+v, %v", want, got, err)
		}
	}
	for _, uri := range []string{
		write("bin", []byte("\x7fELF\x00")),
		write("latin1.txt", []byte("caf\xe9")),
		write("a.wav", []byte("RIFF\x00\x01\x00\x00WAVE")),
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

// tree makes files, or with a / at the end, folders, and is the folder they're in.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	top := t.TempDir()
	for name, text := range files {
		path, mode := filepath.Join(top, name), os.FileMode(0o644)
		if strings.HasPrefix(text, "#!") {
			mode = 0o755
		}
		var err error
		if strings.HasSuffix(name, "/") {
			err = os.Mkdir(path, 0o755)
		} else {
			err = os.WriteFile(path, []byte(text), mode)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return top
}
