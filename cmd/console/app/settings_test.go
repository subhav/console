package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The page's own test (web/test/settings.test.js) has the same examples.
func TestAppSettings(t *testing.T) {
	var all []struct {
		Set map[string]json.RawMessage
		App appSettings
	}
	examples(t, "settings.json", &all)
	for _, e := range all {
		if got := appSettingsOf(e.Set); !reflect.DeepEqual(got, e.App) {
			t.Errorf("%s: %+v, want %+v", e.Set, got, e.App)
		}
	}
}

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

	// The app goes by some itself: what it can, of what's there.
	os.WriteFile(kept, []byte(`{"shell": "fish", "folder": "~/src", "keepOutput": "much", "keepClosed": 5, "keepSessions": "remote", "appearance": "dark"}`), 0o644)
	s := f.app()
	if want := (appSettings{Appearance: "dark", KeepSessions: "remote", forSessions: forSessions{Folder: "~/src", Shell: "fish", KeepClosed: 5}}); !reflect.DeepEqual(s, want) {
		t.Errorf("the app's: %+v, want %+v", s, want)
	}
	if s.keeps(false) || !s.keeps(true) {
		t.Error("remote sessions aren't kept, or others are")
	}
	if got, want := s.but(Config{Args: []string{"-shell=zsh"}}), (forSessions{Folder: "~/src", KeepClosed: 5}); got != want {
		t.Errorf("with a shell asked for: %+v, want %+v", got, want)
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
