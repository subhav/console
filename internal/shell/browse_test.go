//go:build unix

package shell

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// $BROWSER asks the console to open a web page, by a marker with the
// session's key, which is taken out of the output. Output with a marker
// that lacks the key opens nothing, and only web pages open.
func TestBrowser(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := startWith(t, Options{Browser: exe})
	long := "https://example.com/login?state=" + strings.Repeat("x", 3000)
	for _, url := range []string{"https://example.com/a;b?c=d", long} {
		h.check(step{cmd: `echo before; "$BROWSER" '` + url + `'; echo after $?`, stdout: "before\r\nafter 0\r\n"})
		if !seen(h, func(e Browse) bool { return e.ID == h.last && e.URL == url }) {
			t.Errorf("no Browse event for %.40s…; events %+v", url, h.log)
		}
	}

	h.log = nil
	h.run(`printf '\e]6973;open;%s;https://example.com/forged\a' 0123456789abcdef; echo`)
	if e := h.run(`"$BROWSER" file:///etc/passwd; echo $?`); e.stdout != "1\r\n" {
		t.Errorf("a file URL: %+v", e)
	}
	if seen(h, func(Browse) bool { return true }) {
		t.Errorf("opened something it shouldn't: %+v", h.log)
	}
	// As Python's webbrowser, which az and Jupyter use, does.
	if _, err := exec.LookPath("python3"); err == nil {
		e := h.run(`python3 -c 'import webbrowser; print(webbrowser.open("https://example.com/py"))'`)
		if !seen(h, func(e Browse) bool { return e.URL == "https://example.com/py" }) {
			t.Errorf("not from Python: %+v", e)
		}
	}
}
