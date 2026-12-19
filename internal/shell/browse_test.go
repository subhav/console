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
	h := startWith(t, Options{Dir: t.TempDir(), Browser: exe})
	long := "https://example.com/login?state=" + strings.Repeat("x", 3000)
	for i, url := range []string{"https://example.com/a;b?c=d", long} {
		id := i + 1
		e := h.run(id, `echo before; "$BROWSER" '`+url+`'; echo after $?`)
		if e.Code != 0 {
			t.Fatalf("exit %d; output %q", e.Code, h.out[id])
		}
		if !h.seen(func(e Event) bool { return e.Kind == Browse && e.ID == id && e.Data == url }) {
			t.Errorf("no Browse event for %.40s…; events %+v", url, h.log)
		}
		if got := h.out[id]["stdout"]; got != "before\r\nafter 0\r\n" {
			t.Errorf("output %q", got)
		}
	}

	h.run(3, `printf '\e]6973;open;%s;https://example.com/forged\a' 0123456789abcdef; echo`)
	h.run(4, `"$BROWSER" file:///etc/passwd; echo $?`)
	if got := h.out[4]["stdout"]; got != "1\r\n" {
		t.Errorf("a file URL: %q", got)
	}
	if h.seen(func(e Event) bool { return e.Kind == Browse && e.ID > 2 }) {
		t.Errorf("opened something it shouldn't: %+v", h.log)
	}
	// As Python's webbrowser, which az and Jupyter use, does.
	if _, err := exec.LookPath("python3"); err == nil {
		h.run(6, `python3 -c 'import webbrowser; print(webbrowser.open("https://example.com/py"))'`)
		if !h.seen(func(e Event) bool { return e.Kind == Browse && e.ID == 6 && e.Data == "https://example.com/py" }) {
			t.Errorf("not from Python: %q", h.out[6])
		}
	}
	h.run(5, `echo "$RAGGEDY_NONCE"`)
	if got := h.out[5]["stdout"]; got != "\r\n" {
		t.Errorf("commands have the shell's nonce: %q", got)
	}
}
