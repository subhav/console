package app

import (
	"errors"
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
