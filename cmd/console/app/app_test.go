package app

import (
	"errors"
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
