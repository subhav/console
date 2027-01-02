package app

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestAppCommand(t *testing.T) {
	const url = "http://127.0.0.1:1/#token=x"
	// only has just the one browser there, by its name or path.
	only := func(there, path string) func(string) (string, error) {
		return func(name string) (string, error) {
			if name == there {
				return path, nil
			}
			return "", errors.New("not found")
		}
	}
	none := only("", "")

	// On Windows, Edge, and with no Chromium browser, the default.
	t.Setenv("ProgramFiles(x86)", `C:\Program Files (x86)`)
	const edge = `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`
	for _, c := range []struct {
		goos string
		has  func(string) (string, error)
		want []string
	}{
		{"windows", only(edge, edge), []string{edge, "--app=" + url}},
		{"windows", none, []string{"rundll32", "url.dll,FileProtocolHandler", url}},
		{"linux", only("chromium", "/usr/bin/chromium"), []string{"/usr/bin/chromium", "--app=" + url}},
		{"linux", none, []string{"xdg-open", url}},
	} {
		if c.goos == "linux" && runtime.GOOS != "linux" {
			continue
		}
		if got := appCommand(url, c.goos, c.has).Args; !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.goos, got, c.want)
		}
	}
}

func TestWindowBoundsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "window.json")
	if _, ok := loadWindow(path); ok {
		t.Fatal("bounds before any were saved")
	}
	want := Bounds{X: -1200, Y: 40, Width: 900, Height: 600, Text: 15} // on a screen to the left, with larger text
	if err := saveWindow(path, want); err != nil {
		t.Fatal(err)
	}
	if got, ok := loadWindow(path); !ok || got != want {
		t.Errorf("loaded %v, %v; want %v", got, ok, want)
	}
	if err := saveWindow(path, Bounds{Width: 1, Height: 1}); err == nil {
		t.Error("saved a 1x1 window")
	}
	if got, _ := loadWindow(path); got != want {
		t.Errorf("unlikely bounds replaced the last: %v", got)
	}
	// With no place that's likely, the text's size still holds.
	os.WriteFile(path, []byte(`{"text":15}`), 0o644)
	if got, ok := loadWindow(path); ok || got.Text != 15 {
		t.Errorf("loaded %v, %v", got, ok)
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{
		"console":          "console",
		"-dir=/home/a b":   `'-dir=/home/a b'`,
		"it's":             `'it'\''s'`,
		"":                 "''",
		"unix:/tmp/c.sock": "unix:/tmp/c.sock",
	} {
		if got := shellQuote(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

// A host gets this console if it can run it, or else a build for it beside
// this one (console-linux-amd64 beside console.exe).
func TestBinaryFor(t *testing.T) {
	exe := filepath.Join("/opt", "console")
	other := filepath.Join("/opt", "console-plan9-mips")
	own := filepath.Join("/opt", "console-"+runtime.GOOS+"-"+runtime.GOARCH)
	for _, c := range []struct{ goos, goarch, there, want string }{
		{runtime.GOOS, runtime.GOARCH, "", exe},
		{runtime.GOOS, runtime.GOARCH, own, own},
		{"plan9", "mips", other, other},
		{"plan9", "mips", "", ""},
	} {
		got, ok := binaryFor(exe, c.goos, c.goarch, func(p string) bool { return p == c.there })
		if ok != (c.want != "") || ok && got != c.want {
			t.Errorf("for %s/%s with %q there: %q, %v, want %q", c.goos, c.goarch, c.there, got, ok, c.want)
		}
	}
}

func TestOverTabs(t *testing.T) {
	b := Bounds{X: 100, Y: 100, Width: 900, Height: 600}
	for _, tt := range []struct {
		x, y int
		want bool
	}{{100, 100, true}, {999, 140, true}, {1000, 140, false}, {500, 99, false}, {500, 400, false}} {
		if got := b.overTabs(tt.x, tt.y); got != tt.want {
			t.Errorf("overTabs(%d, %d) = %v", tt.x, tt.y, got)
		}
	}
}

type fakeWindow struct{ raised []string }

func (w *fakeWindow) Raise(session string) { w.raised = append(w.raised, session) }

func TestShown(t *testing.T) {
	var s shown
	a, b := &fakeWindow{}, &fakeWindow{}
	s.set(a, []string{"one"})
	s.set(b, []string{"two"})
	s.set(a, []string{"three", "four"})
	if s.raise("one") || !s.raise("three") || !s.raise("four") || !slices.Equal(a.raised, []string{"three", "four"}) || b.raised != nil {
		t.Errorf("raised a for %q, b for %q", a.raised, b.raised)
	}
	ids := s.ids()
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"four", "three", "two"}) {
		t.Errorf("shown: %q", ids)
	}
	s.set(b, []string{""}) // as a page with no session yet says
	if s.raise("two") {
		t.Error("a window that's gone raised")
	}
}

// What a launch tells the app running, to open its window.
func TestPlace(t *testing.T) {
	cwd, _ := os.Getwd()
	for want, c := range map[string]Config{
		"dir=~&host=.":    {},
		"dir=/srv&host=.": {Args: []string{"-dir=/srv"}},
		"dir=" + filepath.Join(cwd, "sub") + "&host=.":  {Args: []string{"-dir=sub"}},
		"dir=sub&host=me@devbox&to=me@devbox":           {SSH: "me@devbox", Args: []string{"-dir=sub"}},
		"dir=~&host=wsl:Debian&to=Debian":               {WSL: true, Distro: "Debian"},
		"dir=~&host=windows:&to=Windows":                {Windows: true},
		"dir=~&host=me@devbox&session=all&to=me@devbox": {SSH: "me@devbox", Attach: "all"},
	} {
		if runtime.GOOS != "linux" {
			t.Skip("named by where sessions run")
		}
		if got, _ := url.QueryUnescape(c.place("").query().Encode()); got != want {
			t.Errorf("%v: %s, want %s", c, got, want)
		}
	}
	if got := (Config{}).place("~/src").Dir; got != "~/src" {
		t.Errorf("with a folder set: %s", got)
	}
	if got := (Config{Args: []string{"-dir=/srv"}}).place("~/src").Dir; got != "/srv" {
		t.Errorf("with a folder set, and another asked for: %s", got)
	}
}

func TestOpenOn(t *testing.T) {
	distros := []string{"Debian", "Ubuntu"}
	for _, c := range []struct {
		host string
		with Config
		want string
	}{
		{"", Config{}, ""},
		{"devbox", Config{}, "devbox"},
		{"Ubuntu", Config{Distro: "Debian"}, "Ubuntu"},
		{"Ubuntu", Config{Distro: "Debian", Args: []string{"-dir=/srv"}}, "Ubuntu"},
		{"devbox", Config{SSH: "other"}, "other"},
		{"Ubuntu", Config{WSL: true, Distro: "Debian"}, "Debian"},
		{"Ubuntu", Config{Windows: true}, "Windows"},
		{"devbox", Config{Args: []string{"-dir=/srv"}}, ""},
		{"devbox", Config{Attach: "all"}, ""},
	} {
		if got := c.with.openOn(c.host, distros); target(got) != c.want {
			t.Errorf("on %q, with %+v: %q, want %q", c.host, c.with, target(got), c.want)
		}
	}
}

func TestOnThisComputer(t *testing.T) {
	distros := []string{"Debian", "Ubuntu"}
	unsaid := ""
	if runtime.GOOS == "windows" {
		unsaid = "Windows"
	}
	for _, c := range []struct {
		with    Config
		distros []string
		want    string
	}{
		{Config{}, distros, unsaid},
		{Config{Windows: true}, distros, "Windows"},
		{Config{WSL: true}, distros, "Debian"},
		{Config{WSL: true, Distro: "Ubuntu"}, distros, "Ubuntu"},
		{Config{WSL: true}, nil, "WSL"},
		{Config{}.openOn("Ubuntu", distros), distros, "Ubuntu"},
	} {
		if got := c.with.onThisComputer(c.distros); target(got) != c.want {
			t.Errorf("%+v, with %q: %q, want %q", c.with, c.distros, target(got), c.want)
		}
	}
}

func TestOpenAddress(t *testing.T) {
	t.Setenv("PATH", "") // it would find nothing to open one
	for link, want := range map[string]bool{
		"https://a.test/": true, "mailto:x@a.test": true,
		"file:///etc/passwd": false, "javascript:alert(1)": false, "-x": false, "": false,
	} {
		if got := openAddress(link); got != want {
			t.Errorf("%q: %v, want %v", link, got, want)
		}
	}
}
