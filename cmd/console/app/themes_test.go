package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestThemes(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "themes"), 0o755)
	os.WriteFile(filepath.Join(dir, "themes", "Mine.json"), []byte("mine"), 0o644)
	os.WriteFile(filepath.Join(dir, "themes", "Dim.json"), []byte("my dim"), 0o644)
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{}"), 0o644)
	s := &server{
		client: fstest.MapFS{
			"static/themes/Dim.json":      {Data: []byte("dim")},
			"static/themes/So Light.json": {Data: []byte("light")},
			"static/themes/LICENSE":       {},
		},
		settings: settingsFile{path: filepath.Join(dir, "settings.json")},
	}
	for path, want := range map[string]string{
		"/themes":               `["Dim","Mine","So Light"]`,
		"/themes/Mine":          "mine",
		"/themes/Dim":           "my dim", // the user's comes first
		"/themes/So%20Light":    "light",
		"/themes/..%2Fsettings": "there's no ../settings.json",
		"/themes/LICENSE":       "there's no LICENSE.json",
	} {
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if got := strings.TrimSpace(w.Body.String()); got != want {
			t.Errorf("%s: %d %s, want %s", path, w.Code, got, want)
		}
	}
}
