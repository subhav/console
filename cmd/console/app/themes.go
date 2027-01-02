package app

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// themes is where themes are, each a file of VS Code's: the user's, in a folder
// beside the settings, and then the console's own. What's in one is the page's to
// know (web/src/app/themes.js).
func (s *server) themes() []fs.FS {
	var dirs []fs.FS
	if s.settings.path != "" {
		dirs = append(dirs, os.DirFS(filepath.Join(filepath.Dir(s.settings.path), "themes")))
	}
	if own, err := fs.Sub(s.client, "static/themes"); err == nil {
		dirs = append(dirs, own)
	}
	return dirs
}

// serveThemes serves the names of those there are.
func (s *server) serveThemes(w http.ResponseWriter, _ *http.Request) {
	names := []string{}
	for _, dir := range s.themes() {
		files, _ := fs.Glob(dir, "*.json")
		for _, file := range files {
			names = append(names, strings.TrimSuffix(file, ".json"))
		}
	}
	slices.Sort(names)
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(slices.Compact(names))
}

// serveTheme serves one, by its name.
func (s *server) serveTheme(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("name") + ".json"
	for _, dir := range s.themes() {
		if data, err := fs.ReadFile(dir, file); err == nil {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(data)
			return
		}
	}
	http.Error(w, fmt.Sprintf("there's no %s", file), http.StatusNotFound)
}
