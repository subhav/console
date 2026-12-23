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
	none := func(string) bool { return false }
	notFound := func(string) (string, error) { return "", errors.New("not found") }
	only := func(path string) func(string) bool { return func(p string) bool { return p == path } }

	// On Windows, Edge, and with no Chromium browser, the default.
	t.Setenv("ProgramFiles(x86)", `C:\Program Files (x86)`)
	edge := `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`
	if got := appCommand(url, "windows", only(edge), notFound).Args; !slices.Equal(got, []string{edge, "--app=" + url}) {
		t.Errorf("Windows: %q", got)
	}
	if got := appCommand(url, "windows", none, notFound).Args; !slices.Equal(got, []string{"rundll32", "url.dll,FileProtocolHandler", url}) {
		t.Errorf("Windows without Edge or Chrome: %q", got)
	}
	if runtime.GOOS != "linux" {
		return
	}
	chromium := func(name string) (string, error) {
		if name == "chromium" {
			return "/usr/bin/chromium", nil
		}
		return "", errors.New("not found")
	}
	if got := appCommand(url, "linux", none, chromium).Args; !slices.Equal(got, []string{"/usr/bin/chromium", "--app=" + url}) {
		t.Errorf("Linux: %q", got)
	}
	if got := appCommand(url, "linux", none, notFound).Args; !slices.Equal(got, []string{"xdg-open", url}) {
		t.Errorf("Linux without a Chromium browser: %q", got)
	}
}

func TestWindowBoundsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "window.json")
	if _, ok := loadWindow(path); ok {
		t.Fatal("bounds before any were saved")
	}
	want := Bounds{X: -1200, Y: 40, Width: 900, Height: 600, Zoom: 1.25} // on a screen to the left, zoomed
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
	// An unlikely zoom is none.
	os.WriteFile(path, []byte(`{"x":0,"y":0,"width":900,"height":600,"zoom":40}`), 0o644)
	if got, _ := loadWindow(path); got.Zoom != 0 {
		t.Errorf("zoom %v", got.Zoom)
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
	if got, ok := binaryFor(exe, runtime.GOOS, runtime.GOARCH, func(string) bool { return false }); !ok || got != exe {
		t.Errorf("same OS and architecture: %q, %v", got, ok)
	}
	beside := filepath.Join("/opt", "console-plan9-mips")
	own := filepath.Join("/opt", "console-"+runtime.GOOS+"-"+runtime.GOARCH)
	if got, ok := binaryFor(exe, runtime.GOOS, runtime.GOARCH, func(string) bool { return true }); !ok || got != own {
		t.Errorf("one beside it for the same: %q, %v", got, ok)
	}
	if got, ok := binaryFor(exe, "plan9", "mips", func(p string) bool { return p == beside }); !ok || got != beside {
		t.Errorf("a build beside it: %q, %v", got, ok)
	}
	if _, ok := binaryFor(exe, "plan9", "mips", func(string) bool { return false }); ok {
		t.Error("a build that isn't there")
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

func TestZoomed(t *testing.T) {
	for _, c := range []struct {
		zoom float64
		key  string
		want float64
	}{
		{1, "in", 1.1},
		{1, "out", 0.9},
		{1.100000023, "in", 1.25},
		{1.100000023, "out", 1},
		{1.2, "in", 1.25}, // between levels, as Ctrl-wheel may leave it
		{1.2, "out", 1.1},
		{5, "in", 5},
		{0.25, "out", 0.25},
		{1.5, "reset", 1},
		{-1, "in", 1.1}, // not known
	} {
		if got := zoomed(c.zoom, c.key); got != c.want {
			t.Errorf("%v %s: %v, want %v", c.zoom, c.key, got, c.want)
		}
	}
}

// What a launch tells the app running, to open its window.
func TestPlace(t *testing.T) {
	cwd, _ := os.Getwd()
	for want, c := range map[string]Config{
		"dir=~&host=.&to=":    {},
		"dir=/srv&host=.&to=": {Args: []string{"-dir=/srv"}},
		"dir=" + filepath.Join(cwd, "sub") + "&host=.&to=": {Args: []string{"-dir=sub"}},
		"dir=sub&host=me@devbox&to=me@devbox":              {SSH: "me@devbox", Args: []string{"-dir=sub"}},
	} {
		if runtime.GOOS != "linux" {
			t.Skip("named by where sessions run")
		}
		if got, _ := url.QueryUnescape(c.place().Encode()); got != want {
			t.Errorf("%v: %s, want %s", c, got, want)
		}
	}
}
