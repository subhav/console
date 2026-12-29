package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	kept := filepath.Join(dir, "dotfiles.json")
	f := &settingsFile{path: filepath.Join(dir, "config", "settings.json")}
	ask := func(method, body string, status int, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		f.serve(w, httptest.NewRequest(method, "/settings", strings.NewReader(body)))
		if got := strings.TrimSpace(w.Body.String()); w.Code != status || !strings.Contains(got, want) {
			t.Errorf("%s %s: %d %s, want %d %s", method, body, w.Code, got, status, want)
		}
	}
	ask("GET", "", http.StatusOK, `{}`)
	ask("POST", `{"font":"Hack","fontSize":15}`, http.StatusOK, `{"font":"Hack","fontSize":15}`)

	// What the console doesn't know stays, and so does a link.
	os.WriteFile(kept, []byte(`{"later": {"a": [1, 2]}, "font": "Hack"}`), 0o644)
	os.Remove(f.path)
	if err := os.Symlink(kept, f.path); err != nil {
		t.Skip(err)
	}
	ask("POST", `{"font":null,"fontSize":14}`, http.StatusOK, `{"fontSize":14,"later":{"a":[1,2]}}`)
	if data, _ := os.ReadFile(kept); !strings.HasPrefix(string(data), "{\n  \"fontSize\": 14,\n") {
		t.Errorf("where the link leads: %s", data)
	}

	// One with a mistake is the user's to fix.
	broken := `{"font": "Hack",}`
	os.WriteFile(kept, []byte(broken), 0o644)
	ask("GET", "", http.StatusInternalServerError, "settings.json: invalid character")
	ask("POST", `{"fontSize":12}`, http.StatusInternalServerError, "settings.json: invalid character")
	if data, _ := os.ReadFile(kept); string(data) != broken {
		t.Errorf("changed to %s", data)
	}
}
