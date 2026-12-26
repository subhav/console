package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Only a file, not an option, and only one that's on an ssh host.
func TestVSCodeRefuses(t *testing.T) {
	t.Setenv("PATH", "") // it would find none to run
	s := &server{sessions: &hosts{}}
	for _, c := range []struct{ host, file string }{
		{"devbox", "--install-extension=x"},
		{"devbox", ""},
		{thisHost, "/a.go:1"},
		{"", "/a.go:1"},
	} {
		w := httptest.NewRecorder()
		s.serveVSCode(w, httptest.NewRequest("POST", "/vscode?host="+c.host, strings.NewReader(c.file)))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%q on %q: %d", c.file, c.host, w.Code)
		}
	}
}
